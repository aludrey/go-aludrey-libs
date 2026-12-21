package firestorerepository_test

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aludrey/go-aludrey-libs/pkg/repository"
	firestorerepository "github.com/aludrey/go-aludrey-libs/pkg/repository/firestore-repository"
	"github.com/aludrey/go-aludrey-libs/pkg/secret"
)

const e2eCollection = "go-aludrey-libs-test"

type e2eEntity struct {
	Id   string `dynamodbav:"id" firestore:"id"`
	Name string `dynamodbav:"name" firestore:"name"`
}

// loadE2EConfig lee de Secrets Manager el key de la cuenta de servicio de
// pruebas; el proyecto sale del propio key.
func loadE2EConfig(t *testing.T) firestorerepository.Config {
	t.Helper()
	credentials, err := secret.GetSecretValue("dev", "go-aludrey-libs", "firestore", "us-east-2")
	require.NoError(t, err)
	var key struct {
		ProjectId string `json:"project_id"`
	}
	require.NoError(t, json.Unmarshal([]byte(credentials), &key))
	return firestorerepository.Config{ProjectId: key.ProjectId, CredentialsJSON: credentials}
}

func TestFirestoreRepositoryLifecycleE2E(t *testing.T) {
	repo, err := firestorerepository.NewFirestoreRepository[e2eEntity](context.Background(), loadE2EConfig(t), e2eCollection, []string{"id"})
	require.NoError(t, err)
	id := uuid.NewString()
	t.Cleanup(func() {
		assert.NoError(t, repo.Delete(map[string]string{"id": id}))
	})

	_, err = repo.Create(e2eEntity{Id: id, Name: "Fanta"})
	require.NoError(t, err)

	found, err := repo.FindById(map[string]string{"id": id})
	require.NoError(t, err)
	assert.Equal(t, "Fanta", found.Name)

	_, err = repo.Update(e2eEntity{Id: id, Name: "Sprite"})
	require.NoError(t, err)

	all, err := repo.FindAll(map[string][]string{"id": {id}})
	require.NoError(t, err)
	assert.Equal(t, []e2eEntity{{Id: id, Name: "Sprite"}}, all)

	require.NoError(t, repo.SoftDelete(map[string]string{"id": id}))
	_, err = repo.FindById(map[string]string{"id": id})
	assert.ErrorIs(t, err, repository.ErrItemNotFound)
}
