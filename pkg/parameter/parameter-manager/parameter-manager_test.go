package parametermanager

import (
	"context"
	"errors"
	"net"
	"os"
	"sync"
	"testing"
	"time"

	gcpparametermanager "cloud.google.com/go/parametermanager/apiv1"
	pb "cloud.google.com/go/parametermanager/apiv1/parametermanagerpb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/api/option"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"
)

const parent = "projects/test-project/locations/northamerica-south1"

// fakeServer is an in-memory Parameter Manager with one item per page.
type fakeServer struct {
	pb.UnimplementedParameterManagerServer
	parameters []*pb.Parameter
	versions   map[string][]*pb.ParameterVersion
	values     map[string]string
	renderErr  map[string]error
	mu         sync.Mutex // guards rendered: reads run in parallel
	rendered   []string
}

func page[T any](items []T, token string) (T, string) {
	i := len(token)
	next := ""
	if i+1 < len(items) {
		next = token + "x"
	}
	return items[i], next
}

func (f *fakeServer) ListParameters(_ context.Context, in *pb.ListParametersRequest) (*pb.ListParametersResponse, error) {
	if in.Parent != parent {
		return nil, errors.New("unexpected parent " + in.Parent)
	}
	if len(f.parameters) == 0 {
		return &pb.ListParametersResponse{}, nil
	}
	p, next := page(f.parameters, in.PageToken)
	return &pb.ListParametersResponse{Parameters: []*pb.Parameter{p}, NextPageToken: next}, nil
}

func (f *fakeServer) ListParameterVersions(_ context.Context, in *pb.ListParameterVersionsRequest) (*pb.ListParameterVersionsResponse, error) {
	v, next := page(f.versions[in.Parent], in.PageToken)
	return &pb.ListParameterVersionsResponse{ParameterVersions: []*pb.ParameterVersion{v}, NextPageToken: next}, nil
}

func (f *fakeServer) RenderParameterVersion(_ context.Context, in *pb.RenderParameterVersionRequest) (*pb.RenderParameterVersionResponse, error) {
	f.mu.Lock()
	f.rendered = append(f.rendered, in.Name)
	f.mu.Unlock()
	if err := f.renderErr[in.Name]; err != nil {
		return nil, err
	}
	return &pb.RenderParameterVersionResponse{RenderedPayload: []byte(f.values[in.Name])}, nil
}

type version struct {
	id, value string
	age       time.Duration
	disabled  bool
}

func (f *fakeServer) add(id string, app string, versions ...version) {
	name := parent + "/parameters/" + id
	f.parameters = append(f.parameters, &pb.Parameter{Name: name, Labels: map[string]string{"app": app}})
	for _, v := range versions {
		versionName := name + "/versions/" + v.id
		f.versions[name] = append(f.versions[name], &pb.ParameterVersion{
			Name:       versionName,
			CreateTime: timestamppb.New(time.Unix(1_800_000_000, 0).Add(-v.age)),
			Disabled:   v.disabled,
		})
		f.values[versionName] = v.value
	}
}

func newFake() *fakeServer {
	return &fakeServer{versions: map[string][]*pb.ParameterVersion{}, values: map[string]string{}, renderErr: map[string]error{}}
}

func newProvider(t *testing.T, fake *fakeServer) *ParameterManagerProvider {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	pb.RegisterParameterManagerServer(server, fake)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	provider, err := NewParameterManagerProvider("test-project", "northamerica-south1")
	require.NoError(t, err)
	provider.connect = func(ctx context.Context, region string) (parameterApi, error) {
		assert.Equal(t, "northamerica-south1", region)
		client, err := gcpparametermanager.NewClient(ctx,
			option.WithEndpoint(listener.Addr().String()),
			option.WithoutAuthentication(),
			option.WithGRPCDialOption(grpc.WithTransportCredentials(insecure.NewCredentials())))
		return googleClient{client: client}, err
	}
	return provider
}

func TestLoadSetsOnlyTheParametersOfTheApp(t *testing.T) {
	fake := newFake()
	fake.add("dev-api-log_level", "api", version{id: "v1", value: "3"})
	fake.add("dev-api-layouts-back_port", "api-layouts", version{id: "v1", value: "9999"})
	fake.add("stage-api-log_level", "api", version{id: "v1", value: "5"})
	fake.add("dev-api-app_port", "api", version{id: "v1", value: "8080"})
	t.Setenv("LOG_LEVEL", "previous")
	t.Setenv("APP_PORT", "")
	t.Setenv("LAYOUTS-BACK_PORT", "untouched")

	require.NoError(t, newProvider(t, fake).Load(context.Background(), "DEV", "API"))

	assert.Equal(t, "3", os.Getenv("LOG_LEVEL"), "overwrites the existing variable")
	assert.Equal(t, "8080", os.Getenv("APP_PORT"), "reads all the pages")
	assert.Equal(t, "untouched", os.Getenv("LAYOUTS-BACK_PORT"))
	assert.Len(t, fake.rendered, 2)
}

func TestLoadReadsTheNewestEnabledVersion(t *testing.T) {
	fake := newFake()
	fake.add("dev-api-log_level", "api",
		version{id: "old", value: "1", age: 2 * time.Hour},
		version{id: "current", value: "2", age: time.Hour},
		version{id: "disabled", value: "3", disabled: true},
		version{id: "older", value: "4", age: 3 * time.Hour})
	t.Setenv("LOG_LEVEL", "")

	require.NoError(t, newProvider(t, fake).Load(context.Background(), "dev", "api"))

	assert.Equal(t, "2", os.Getenv("LOG_LEVEL"))
}

func TestLoadSetsNothingWhenAReadFails(t *testing.T) {
	fake := newFake()
	fake.add("dev-api-app_port", "api", version{id: "v1", value: "8080"})
	fake.add("dev-api-log_level", "api", version{id: "v1", value: "3"})
	fake.renderErr[parent+"/parameters/dev-api-log_level/versions/v1"] = errors.New("boom")
	t.Setenv("APP_PORT", "previous")

	err := newProvider(t, fake).Load(context.Background(), "dev", "api")

	assert.ErrorContains(t, err, "dev-api-log_level")
	assert.ErrorContains(t, err, "boom")
	assert.Equal(t, "previous", os.Getenv("APP_PORT"))
}

func TestLoadFailsWithoutEnabledVersions(t *testing.T) {
	fake := newFake()
	fake.add("dev-api-log_level", "api", version{id: "v1", value: "3", disabled: true})

	err := newProvider(t, fake).Load(context.Background(), "dev", "api")

	assert.ErrorContains(t, err, "no enabled version")
}

func TestLoadWithoutParametersIsNotAnError(t *testing.T) {
	assert.NoError(t, newProvider(t, newFake()).Load(context.Background(), "dev", "api"))
}

func TestLoadReturnsConnectError(t *testing.T) {
	provider, err := NewParameterManagerProvider("p", "r")
	require.NoError(t, err)
	provider.connect = func(context.Context, string) (parameterApi, error) { return nil, errors.New("boom") }
	assert.ErrorContains(t, provider.Load(context.Background(), "dev", "api"), "create client: boom")
}

func TestNewParameterManagerProviderRequiresProjectAndRegion(t *testing.T) {
	_, err := NewParameterManagerProvider("", "northamerica-south1")
	assert.ErrorContains(t, err, "GOOGLE_CLOUD_PROJECT")
	_, err = NewParameterManagerProvider("test-project", "")
	assert.ErrorContains(t, err, "GCP_REGION")
}
