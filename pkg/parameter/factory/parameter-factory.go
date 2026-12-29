package factory

import (
	"context"
	"fmt"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	parametermanager "github.com/aludrey/go-aludrey-libs/pkg/parameter/parameter-manager"
)

// ParameterProvider carga los parámetros de una app como variables de entorno.
// Está acá y no en pkg/parameter porque LoadParameters usa esta factory, y Go
// no permite el import circular.
type ParameterProvider interface {
	Load(ctx context.Context, environment string, appName string) error
}

// New devuelve el ParameterProvider de cloud: Parameter Manager en GCP y ssm en
// AWS. Recibe el de AWS porque su implementación está en pkg/parameter.
func New(cloud commons.Cloud, ssm ParameterProvider) (ParameterProvider, error) {
	switch cloud {
	case commons.CLOUD_AWS:
		return ssm, nil
	case commons.CLOUD_GCP:
		// Sin devolverlo directo: un puntero nil dentro de la interfaz no es nil.
		provider, err := parametermanager.FromEnv()
		if err != nil {
			return nil, err
		}
		return provider, nil
	default:
		return nil, fmt.Errorf("%w: %q", commons.ErrUnsupportedCloud, cloud)
	}
}
