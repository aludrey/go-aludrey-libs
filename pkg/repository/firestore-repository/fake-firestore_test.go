package firestorerepository

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"

	"cloud.google.com/go/firestore"
	pb "cloud.google.com/go/firestore/apiv1/firestorepb"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

// fakeFirestore is an in-memory Firestore server: it stores the committed
// documents, answers gets and queries with "in" filters, and keeps the last
// request of each kind.
type fakeFirestore struct {
	pb.UnimplementedFirestoreServer
	mutex     sync.Mutex
	documents map[string]*pb.Document
	commits   []*pb.CommitRequest
	query     *pb.StructuredQuery
	err       error
	commitErr error
}

const (
	testProject   = "test-project"
	documentsRoot = "projects/" + testProject + "/databases/(default)/documents"
)

func newFakeFirestore(t *testing.T) (*fakeFirestore, *firestore.Client) {
	t.Helper()
	fake := &fakeFirestore{documents: make(map[string]*pb.Document)}

	listener := bufconn.Listen(1024 * 1024)
	server := grpc.NewServer()
	pb.RegisterFirestoreServer(server, fake)
	go func() {
		if err := server.Serve(listener); err != nil {
			t.Errorf("fake firestore stopped: %v", err)
		}
	}()

	conn, err := grpc.NewClient("passthrough:///bufnet",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) {
			return listener.DialContext(ctx)
		}),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)

	client, err := firestore.NewClient(context.Background(), testProject, option.WithGRPCConn(conn))
	require.NoError(t, err)
	t.Cleanup(func() {
		require.NoError(t, client.Close())
		server.Stop()
	})
	return fake, client
}

func (f *fakeFirestore) put(collection string, id string, fields map[string]*pb.Value) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	name := documentsRoot + "/" + collection + "/" + id
	f.documents[name] = &pb.Document{Name: name, Fields: fields, CreateTime: timestamppb.Now(), UpdateTime: timestamppb.Now()}
}

func (f *fakeFirestore) stored(collection string, id string) *pb.Document {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	return f.documents[documentsRoot+"/"+collection+"/"+id]
}

func (f *fakeFirestore) lastCommit() *pb.CommitRequest {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if len(f.commits) == 0 {
		return nil
	}
	return f.commits[len(f.commits)-1]
}

func (f *fakeFirestore) BatchGetDocuments(request *pb.BatchGetDocumentsRequest, stream pb.Firestore_BatchGetDocumentsServer) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	if f.err != nil {
		return f.err
	}
	for _, name := range request.Documents {
		response := &pb.BatchGetDocumentsResponse{ReadTime: timestamppb.Now()}
		if document, ok := f.documents[name]; ok {
			response.Result = &pb.BatchGetDocumentsResponse_Found{Found: document}
		} else {
			response.Result = &pb.BatchGetDocumentsResponse_Missing{Missing: name}
		}
		if err := stream.Send(response); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeFirestore) Commit(_ context.Context, request *pb.CommitRequest) (*pb.CommitResponse, error) {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.commits = append(f.commits, request)
	if f.err != nil {
		return nil, f.err
	}
	if f.commitErr != nil {
		return nil, f.commitErr
	}
	results := make([]*pb.WriteResult, 0, len(request.Writes))
	for _, write := range request.Writes {
		if name := write.GetDelete(); name != "" {
			delete(f.documents, name)
		} else if err := f.applyUpdate(write); err != nil {
			return nil, err
		}
		results = append(results, &pb.WriteResult{UpdateTime: timestamppb.Now()})
	}
	return &pb.CommitResponse{WriteResults: results, CommitTime: timestamppb.Now()}, nil
}

func (f *fakeFirestore) RunQuery(request *pb.RunQueryRequest, stream pb.Firestore_RunQueryServer) error {
	f.mutex.Lock()
	defer f.mutex.Unlock()
	f.query = request.GetStructuredQuery()
	if f.err != nil {
		return f.err
	}
	prefix := request.Parent + "/" + f.query.From[0].CollectionId + "/"
	for name, document := range f.documents {
		if !strings.HasPrefix(name, prefix) || !matches(document, f.query.Where) {
			continue
		}
		if err := stream.Send(&pb.RunQueryResponse{Document: document, ReadTime: timestamppb.Now()}); err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeFirestore) applyUpdate(write *pb.Write) error {
	incoming := write.GetUpdate()
	current, exists := f.documents[incoming.Name]
	if write.CurrentDocument.GetExists() && !exists {
		return status.Errorf(codes.NotFound, "no document to update: %s", incoming.Name)
	}
	if write.UpdateMask == nil || !exists {
		current = &pb.Document{Name: incoming.Name, Fields: make(map[string]*pb.Value), CreateTime: timestamppb.Now()}
	}
	if write.UpdateMask == nil {
		current.Fields = incoming.Fields
	}
	for _, path := range write.UpdateMask.GetFieldPaths() {
		field := strings.Trim(path, "`")
		if value, ok := incoming.Fields[field]; ok {
			current.Fields[field] = value
		} else {
			delete(current.Fields, field)
		}
	}
	current.UpdateTime = timestamppb.Now()
	f.documents[incoming.Name] = current
	return nil
}

func matches(document *pb.Document, filter *pb.StructuredQuery_Filter) bool {
	if filter == nil {
		return true
	}
	if composite := filter.GetCompositeFilter(); composite != nil {
		for _, inner := range composite.Filters {
			if !matches(document, inner) {
				return false
			}
		}
		return true
	}
	fieldFilter := filter.GetFieldFilter()
	value := document.Fields[fieldFilter.Field.FieldPath]
	for _, candidate := range fieldFilter.Value.GetArrayValue().GetValues() {
		if value != nil && proto.Equal(value, candidate) {
			return true
		}
	}
	return false
}

func stringValue(value string) *pb.Value {
	return &pb.Value{ValueType: &pb.Value_StringValue{StringValue: value}}
}

func nullValue() *pb.Value {
	return &pb.Value{ValueType: &pb.Value_NullValue{}}
}
