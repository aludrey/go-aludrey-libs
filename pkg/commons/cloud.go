package commons

import (
	"errors"
	"os"
	"strings"
)

// Cloud identifica la nube de un recurso. Los paquetes que existen en las dos
// nubes ofrecen una factory que elige la implementación según este valor.
type Cloud string

const (
	CLOUD_AWS Cloud = "AWS"
	CLOUD_GCP Cloud = "GCP"
)

// ErrUnsupportedCloud se devuelve cuando un recurso no tiene implementación
// para la nube pedida.
var ErrUnsupportedCloud = errors.New("commons: unsupported cloud")

// DetectCloud devuelve la nube en la que corre la app. CLOUD_PROVIDER ("aws" o
// "gcp") tiene prioridad; si no está, es GCP cuando existe GOOGLE_CLOUD_PROJECT
// y AWS en cualquier otro caso. Una app en AWS que define GOOGLE_CLOUD_PROJECT
// (por ejemplo, para usar BigQuery) necesita CLOUD_PROVIDER=aws.
func DetectCloud() Cloud {
	switch cloud := Cloud(strings.ToUpper(strings.TrimSpace(os.Getenv("CLOUD_PROVIDER")))); cloud {
	case CLOUD_AWS, CLOUD_GCP:
		return cloud
	}
	if GcpProjectId() != "" {
		return CLOUD_GCP
	}
	return CLOUD_AWS
}

// GcpProjectId devuelve el proyecto de GCP, o "" si no está definido.
func GcpProjectId() string { return os.Getenv("GOOGLE_CLOUD_PROJECT") }
