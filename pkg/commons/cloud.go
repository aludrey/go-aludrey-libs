package commons

import "errors"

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
