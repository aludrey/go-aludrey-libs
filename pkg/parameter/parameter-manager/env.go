package parametermanager

import (
	"context"
	"fmt"
	"log"
	"os"
	"path"
	"strings"
	"time"

	"cloud.google.com/go/compute/metadata"
	"github.com/aludrey/go-aludrey-libs/pkg/commons"
)

const metadataTimeout = 5 * time.Second

// FromEnv crea el provider a partir del entorno: GOOGLE_CLOUD_PROJECT y
// GCP_REGION (en un servicio de Cloud Run, por defecto la región del servicio).
// Sólo usa las variables ya definidas con PARAMETER_PROVIDER=env, y también
// cuando no hay región fuera de un servicio de Cloud Run (CI, tests).
func FromEnv() (*ParameterManagerProvider, error) {
	switch source := strings.ToLower(os.Getenv("PARAMETER_PROVIDER")); source {
	case "":
	case "env":
		return &ParameterManagerProvider{envOnly: true}, nil
	default:
		return nil, fmt.Errorf("parametermanager: unsupported PARAMETER_PROVIDER %q", source)
	}
	region := os.Getenv("GCP_REGION")
	if region == "" {
		// Cloud Run define K_SERVICE en los servicios, no en los jobs.
		if os.Getenv("K_SERVICE") == "" {
			log.Print("parametermanager: GCP_REGION is empty outside a Cloud Run service, using only environment variables")
			return &ParameterManagerProvider{envOnly: true}, nil
		}
		var err error
		if region, err = cloudRunRegion(); err != nil {
			return nil, err
		}
	}
	return NewParameterManagerProvider(commons.GcpProjectId(), region)
}

// cloudRunRegion pide la región al servidor de metadatos, que responde
// projects/<número>/regions/<región>.
func cloudRunRegion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), metadataTimeout)
	defer cancel()
	region, err := metadata.GetWithContext(ctx, "instance/region")
	if err != nil {
		return "", fmt.Errorf("parametermanager: read region from metadata server: %w", err)
	}
	return path.Base(region), nil
}
