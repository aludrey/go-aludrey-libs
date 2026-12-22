package factory

import (
	"context"
	"testing"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	dynamorepository "github.com/aludrey/go-aludrey-libs/pkg/repository/dynamo-repository-v2"
	firestorerepository "github.com/aludrey/go-aludrey-libs/pkg/repository/firestore-repository"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type product struct {
	Id string `dynamodbav:"id" firestore:"id"`
}

func TestNewAws(t *testing.T) {
	repo, err := New[product](context.Background(), Config{Cloud: commons.CLOUD_AWS, AwsRegion: "us-east-2"}, "products", []string{"id"})

	require.NoError(t, err)
	assert.IsType(t, &dynamorepository.DynamoRepository[product]{}, repo)
}

func TestNewGcp(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8681")
	config := Config{Cloud: commons.CLOUD_GCP, GcpConfig: firestorerepository.Config{
		ProjectId:       "test-project",
		CredentialsJSON: `{"type":"service_account"}`,
	}}

	repo, err := New[product](context.Background(), config, "products", []string{"id"})

	require.NoError(t, err)
	assert.IsType(t, &firestorerepository.FirestoreRepository[product]{}, repo)
}

func TestNewGcpWithoutCredentials(t *testing.T) {
	_, err := New[product](context.Background(), Config{Cloud: commons.CLOUD_GCP, GcpConfig: firestorerepository.Config{ProjectId: "test-project"}}, "products", []string{"id"})

	assert.ErrorIs(t, err, firestorerepository.ErrEmptyCredentials)
}

func TestNewUnsupportedCloud(t *testing.T) {
	_, err := New[product](context.Background(), Config{Cloud: "AZURE"}, "products", []string{"id"})

	assert.ErrorIs(t, err, commons.ErrUnsupportedCloud)
}
