package queue

import (
	"context"
	"errors"
)

// Message es un mensaje leído de una cola, igual en cualquier nube.
type Message struct {
	MessageId string
	Body      string
	// ReceiptHandle identifica esta lectura del mensaje: se usa para borrarlo
	// o cambiar su visibilidad.
	ReceiptHandle string
	Attributes    map[string]string
}

// ReceiveOptions configura una lectura de la cola.
type ReceiveOptions struct {
	// MaxNumberOfMessages a devolver, de 1 a 10.
	MaxNumberOfMessages int64
	// VisibilityTimeout en segundos durante los que los mensajes leídos
	// quedan ocultos para otros consumidores. Cero los deja visibles: sirve
	// para leer la cola sin tomar los mensajes.
	VisibilityTimeout int64
	// WaitTimeSeconds de long polling, de 0 a 20. Con cero la lectura puede
	// volver vacía o incompleta aunque la cola tenga mensajes.
	WaitTimeSeconds int64
}

// ErrInvalidMessageCount se devuelve cuando la nube informa una cantidad de
// mensajes que no es un número.
var ErrInvalidMessageCount = errors.New("queue: invalid approximate message count")

// QueueProvider es una cola de mensajes. Cada nube la implementa en su
// subpaquete y factory.New elige cuál según la configuración. Todas las
// operaciones respetan la cancelación de ctx.
type QueueProvider interface {
	// QueueURL resuelve la URL de una cola por su nombre.
	QueueURL(ctx context.Context, queueName string) (string, error)
	SendMessage(ctx context.Context, queueURL string, body string, delaySeconds int64) error
	ReceiveMessages(ctx context.Context, queueURL string, opts ReceiveOptions) ([]Message, error)
	// ApproximateMessageCount devuelve la cantidad aproximada de mensajes
	// visibles de la cola.
	ApproximateMessageCount(ctx context.Context, queueURL string) (int64, error)
	// ChangeMessageVisibility cambia los segundos que un mensaje leído queda
	// oculto: más tiempo para terminar de procesarlo, o cero para liberarlo.
	ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int64) error
	DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error
}
