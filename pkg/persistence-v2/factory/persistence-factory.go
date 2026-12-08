package factory

import (
	"fmt"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	persistence "github.com/aludrey/go-aludrey-libs/pkg/persistence-v2"
	cloudstorage "github.com/aludrey/go-aludrey-libs/pkg/persistence-v2/cloud-storage"
	"github.com/aludrey/go-aludrey-libs/pkg/persistence-v2/s3"
)

// Config elige la nube del almacenamiento y trae lo que necesita cada una:
// AwsRegion para S3, GcpConfig (la clave de la cuenta de servicio) para
// Cloud Storage.
type Config struct {
	Cloud     commons.Cloud
	AwsRegion string
	GcpConfig cloudstorage.GCPConfig
}

// New devuelve el PersistenceProvider de la nube de config, para que quien lo
// usa no dependa de cuál es.
func New(config Config) (persistence.PersistenceProvider, error) {
	switch config.Cloud {
	case commons.CLOUD_AWS:
		return s3.NewS3PersistenceProvider(config.AwsRegion), nil
	case commons.CLOUD_GCP:
		return cloudstorage.NewGCPPersistenceProvider(config.GcpConfig)
	default:
		return nil, fmt.Errorf("%w: %q", commons.ErrUnsupportedCloud, config.Cloud)
	}
}
