package factory

import (
	"context"
	"fmt"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	"github.com/aludrey/go-aludrey-libs/pkg/repository"
	dynamorepository "github.com/aludrey/go-aludrey-libs/pkg/repository/dynamo-repository-v2"
	firestorerepository "github.com/aludrey/go-aludrey-libs/pkg/repository/firestore-repository"
)

// Config elige la nube del repositorio y trae lo que necesita cada una:
// AwsRegion para DynamoDB, GcpConfig (proyecto, base y credenciales) para
// Firestore.
type Config struct {
	Cloud     commons.Cloud
	AwsRegion string
	GcpConfig firestorerepository.Config
}

// New devuelve el Repository de la nube de config sobre name (la tabla de
// DynamoDB o la colección de Firestore), cuyo ID son los campos keys en orden.
// En DynamoDB activa WithPagination, para que FindAll devuelva todos los
// registros en las dos nubes.
func New[T interface{}](ctx context.Context, config Config, name string, keys []string) (repository.Repository[T], error) {
	switch config.Cloud {
	case commons.CLOUD_AWS:
		return dynamorepository.NewDynamoRepository[T](config.AwsRegion, name, keys, dynamorepository.WithPagination()), nil
	case commons.CLOUD_GCP:
		return firestorerepository.NewFirestoreRepository[T](ctx, config.GcpConfig, name, keys)
	default:
		return nil, fmt.Errorf("%w: %q", commons.ErrUnsupportedCloud, config.Cloud)
	}
}
