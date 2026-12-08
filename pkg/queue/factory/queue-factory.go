package factory

import (
	"fmt"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	"github.com/aludrey/go-aludrey-libs/pkg/queue"
	"github.com/aludrey/go-aludrey-libs/pkg/queue/sqs"
)

// Config elige la nube de la cola. Hoy sólo hay implementación para AWS
// (SQS); otra nube devuelve commons.ErrUnsupportedCloud hasta que se agregue
// su subpaquete.
type Config struct {
	Cloud     commons.Cloud
	AwsRegion string
}

// New devuelve el QueueProvider de la nube de config.
func New(config Config) (queue.QueueProvider, error) {
	switch config.Cloud {
	case commons.CLOUD_AWS:
		return sqs.NewSQSQueueProvider(config.AwsRegion)
	default:
		return nil, fmt.Errorf("%w: %q", commons.ErrUnsupportedCloud, config.Cloud)
	}
}
