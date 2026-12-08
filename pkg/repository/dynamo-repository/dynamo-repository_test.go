package dynamorepository

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/dynamodb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type product struct {
	Id   string
	Name string
}

// fakeDynamo is a DynamoDB endpoint that answers each operation with its
// configured body (or a 400 for an operation listed in failing) and keeps the
// requests it receives by operation.
type fakeDynamo struct {
	responses map[string]string
	failing   map[string]bool
	requests  map[string]map[string]any
}

// newRepository registers a client of a fake endpoint for a region used only
// by this test and returns a repository over it.
func newRepository(t *testing.T, fake *fakeDynamo) *DynamoRepository[product] {
	t.Helper()

	fake.requests = map[string]map[string]any{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		operation := strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "DynamoDB_20120810.")
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		request := map[string]any{}
		require.NoError(t, json.Unmarshal(body, &request))
		fake.requests[operation] = request

		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		if fake.failing[operation] {
			w.WriteHeader(http.StatusBadRequest)
			_, err = w.Write([]byte(`{"__type":"com.amazonaws.dynamodb.v20120810#ResourceNotFoundException","message":"missing"}`))
			require.NoError(t, err)
			return
		}
		response, ok := fake.responses[operation]
		if !ok {
			response = `{}`
		}
		_, err = w.Write([]byte(response))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	sess, err := session.NewSession(&aws.Config{
		Region:      aws.String("us-east-2"),
		Endpoint:    aws.String(server.URL),
		Credentials: credentials.NewStaticCredentials("AKIDTEST", "SECRETTEST", ""),
		MaxRetries:  aws.Int(0),
	})
	require.NoError(t, err)
	region := "test-" + t.Name()
	clients[region] = dynamodb.New(sess)
	t.Cleanup(func() { delete(clients, region) })

	return NewDynamoRepository[product](region, "products").(*DynamoRepository[product])
}

const storedFanta = `{"Id":{"S":"1"},"Name":{"S":"Fanta"}}`

func TestGetClientIsCachedByRegion(t *testing.T) {
	first := getClient("eu-west-3")
	t.Cleanup(func() { delete(clients, "eu-west-3") })

	assert.Same(t, first, getClient("eu-west-3"))
}

func TestFindAll(t *testing.T) {
	fake := &fakeDynamo{responses: map[string]string{"Scan": `{"Items":[` + storedFanta + `]}`}}
	repo := newRepository(t, fake)

	result, err := repo.FindAll(map[string][]string{"Name": {"Fanta"}})

	require.NoError(t, err)
	assert.Equal(t, []product{{Id: "1", Name: "Fanta"}}, result)
	assert.Equal(t, "(#Name_0 = :Name_0) AND (attribute_not_exists(#DeletedAt) or #DeletedAt = :null)", fake.requests["Scan"]["FilterExpression"])
}

func TestFindAllError(t *testing.T) {
	repo := newRepository(t, &fakeDynamo{failing: map[string]bool{"Scan": true}})

	_, err := repo.FindAll(nil)

	assert.Error(t, err)
}

func TestFindById(t *testing.T) {
	fake := &fakeDynamo{responses: map[string]string{"GetItem": `{"Item":` + storedFanta + `}`}}
	repo := newRepository(t, fake)

	result, err := repo.FindById(map[string]string{"Id": "1"})

	require.NoError(t, err)
	assert.Equal(t, &product{Id: "1", Name: "Fanta"}, result)
	assert.Equal(t, map[string]any{"Id": map[string]any{"S": "1"}}, fake.requests["GetItem"]["Key"])
}

func TestFindByIdNotFound(t *testing.T) {
	deleted := `{"Item":{"Id":{"S":"1"},"DeletedAt":{"S":"2026-12-08T10:00:00Z"}}}`
	for _, fake := range []*fakeDynamo{{}, {responses: map[string]string{"GetItem": deleted}}, {failing: map[string]bool{"GetItem": true}}} {
		_, err := newRepository(t, fake).FindById(map[string]string{"Id": "1"})
		assert.Error(t, err)
	}
}

func TestCreateAndUpdateWriteTheItem(t *testing.T) {
	fake := &fakeDynamo{}
	repo := newRepository(t, fake)

	_, err := repo.Create(product{Id: "1", Name: "Fanta"})
	require.NoError(t, err)
	item := fake.requests["PutItem"]["Item"].(map[string]any)
	assert.Contains(t, item, "CreatedAt")
	assert.Contains(t, item, "UpdatedAt")

	_, err = repo.Update(product{Id: "1", Name: "Sprite"})
	require.NoError(t, err)
	item = fake.requests["PutItem"]["Item"].(map[string]any)
	assert.Equal(t, map[string]any{"S": "Sprite"}, item["Name"])
	assert.NotContains(t, item, "CreatedAt")
}

func TestCreateAndUpdateErrors(t *testing.T) {
	repo := newRepository(t, &fakeDynamo{failing: map[string]bool{"PutItem": true}})

	_, err := repo.Create(product{Id: "1"})
	assert.Error(t, err)
	_, err = repo.Update(product{Id: "1"})
	assert.Error(t, err)
}

func TestDelete(t *testing.T) {
	fake := &fakeDynamo{}

	err := newRepository(t, fake).Delete(map[string]string{"Id": "1"})

	require.NoError(t, err)
	assert.Equal(t, "products", fake.requests["DeleteItem"]["TableName"])
}

func TestSoftDelete(t *testing.T) {
	fake := &fakeDynamo{responses: map[string]string{"GetItem": `{"Item":` + storedFanta + `}`}}

	err := newRepository(t, fake).SoftDelete(map[string]string{"Id": "1"})

	require.NoError(t, err)
	assert.Contains(t, fake.requests["PutItem"]["Item"], "DeletedAt")
}

func TestSoftDeleteErrors(t *testing.T) {
	err := newRepository(t, &fakeDynamo{}).SoftDelete(map[string]string{"Id": "1"})
	assert.Error(t, err)

	fake := &fakeDynamo{responses: map[string]string{"GetItem": `{"Item":` + storedFanta + `}`}, failing: map[string]bool{"PutItem": true}}
	err = newRepository(t, fake).SoftDelete(map[string]string{"Id": "1"})
	assert.Error(t, err)
}
