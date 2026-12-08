package queue

import (
	"context"
	"fmt"
	"log"
	"strconv"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	"github.com/aludrey/go-aludrey-libs/pkg/entity"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/sqs"
)

var (
	sqsClient *sqs.SQS
	config    *entity.Config = commons.GetConfig()
)

func createSQSClient() error {
	sess, err := session.NewSession(&aws.Config{
		Region: aws.String(config.AwsRegion)},
	)
	if err != nil {
		log.Printf("Error creating session: %v", err)
		return err
	}

	sqsClient = sqs.New(sess)

	return nil
}

func validateInit() error {
	if sqsClient == nil {
		return createSQSClient()
	}

	return nil
}

func GetMessagesAvailable(queueURL string) (int64, error) {
	err := validateInit()
	if err != nil {
		log.Printf("Error validating init: %v", err)
		return 0, err
	}

	// Get the number of messages available in the queue
	result, err := sqsClient.GetQueueAttributes(&sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: aws.StringSlice([]string{"ApproximateNumberOfMessages"}),
	})
	if err != nil {
		return 0, err
	}

	mensajes := *result.Attributes["ApproximateNumberOfMessages"]
	cantMsg, err := strconv.ParseInt(mensajes, 10, 64)
	if err != nil {
		return 0, err
	}

	return cantMsg, nil
}

func SendMessage(queueURL string, message string, delaySeconds int64) error {
	err := validateInit()
	if err != nil {
		log.Printf("Error validating init: %v", err)
		return err
	}

	// Send message to SQS queue
	_, err = sqsClient.SendMessage(&sqs.SendMessageInput{
		MessageBody:  aws.String(message),
		QueueUrl:     &queueURL,
		DelaySeconds: aws.Int64(delaySeconds),
	})
	if err != nil {
		log.Println("Error sending message to SQS ", err)
		return err
	}

	return nil
}

func DeleteMessage(queueURL string, receiptHandle string) error {
	err := validateInit()
	if err != nil {
		log.Printf("Error validating init: %v", err)
		return err
	}

	// Delete the message from the SQS queue
	input := &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	}

	_, err = sqsClient.DeleteMessage(input)
	if err != nil {
		return err
	}

	return nil
}

func GetMessages(queueURL string, maxNumberOfMessages int64, visibilityTimeout int64) ([]*sqs.Message, error) {
	err := validateInit()
	if err != nil {
		log.Printf("Error validating init: %v", err)
		return nil, err
	}

	// Receive messages from SQS queue
	result, err := sqsClient.ReceiveMessage(&sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: aws.Int64(maxNumberOfMessages),
		VisibilityTimeout:   aws.Int64(visibilityTimeout),
	})
	if err != nil {
		log.Println("Error receiving message from SQS ", err)
		return nil, err
	}

	return result.Messages, err
}

// GetQueueURL resuelve la URL de una cola por su nombre en la cuenta de las credenciales en uso, para no
// fijar el ID de cuenta en la configuración de quien la consume.
func GetQueueURL(queueName string) (string, error) {
	err := validateInit()
	if err != nil {
		log.Printf("Error validando la inicializacion: %v", err)
		return "", err
	}

	result, err := sqsClient.GetQueueUrl(&sqs.GetQueueUrlInput{
		QueueName: aws.String(queueName),
	})
	if err != nil {
		log.Printf("Error obteniendo la URL de la cola %s: %v", queueName, err)
		return "", err
	}

	return aws.StringValue(result.QueueUrl), nil
}

// ReceiveOptions configura una lectura de la cola.
type ReceiveOptions struct {
	// MaxNumberOfMessages a devolver, de 1 a 10.
	MaxNumberOfMessages int64
	// VisibilityTimeout en segundos durante los que los mensajes leídos
	// quedan ocultos para otros consumidores. Cero los deja visibles: sirve
	// para leer la cola sin tomar los mensajes.
	VisibilityTimeout int64
	// WaitTimeSeconds de long polling, de 0 a 20. Con cero la lectura consulta
	// sólo algunos servidores de SQS y puede volver vacía o incompleta aunque
	// la cola tenga mensajes.
	WaitTimeSeconds int64
}

// ReceiveMessages lee mensajes de la cola según opts. A diferencia de
// GetMessages, admite long polling y respeta la cancelación de ctx.
func ReceiveMessages(ctx context.Context, queueURL string, opts ReceiveOptions) ([]*sqs.Message, error) {
	err := validateInit()
	if err != nil {
		return nil, err
	}

	result, err := sqsClient.ReceiveMessageWithContext(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: aws.Int64(opts.MaxNumberOfMessages),
		VisibilityTimeout:   aws.Int64(opts.VisibilityTimeout),
		WaitTimeSeconds:     aws.Int64(opts.WaitTimeSeconds),
	})
	if err != nil {
		return nil, fmt.Errorf("receiving messages from %s: %w", queueURL, err)
	}

	return result.Messages, nil
}

// ApproximateMessageCount devuelve la cantidad aproximada de mensajes
// visibles de la cola, como GetMessagesAvailable pero respetando ctx.
func ApproximateMessageCount(ctx context.Context, queueURL string) (int64, error) {
	err := validateInit()
	if err != nil {
		return 0, err
	}

	result, err := sqsClient.GetQueueAttributesWithContext(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: aws.StringSlice([]string{sqs.QueueAttributeNameApproximateNumberOfMessages}),
	})
	if err != nil {
		return 0, fmt.Errorf("reading the attributes of %s: %w", queueURL, err)
	}

	value := aws.StringValue(result.Attributes[sqs.QueueAttributeNameApproximateNumberOfMessages])
	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("invalid approximate message count %q: %w", value, err)
	}

	return count, nil
}

// ChangeMessageVisibility cambia los segundos que un mensaje ya leído queda
// oculto: más tiempo para terminar de procesarlo, o cero para liberarlo.
func ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int64) error {
	err := validateInit()
	if err != nil {
		return err
	}

	_, err = sqsClient.ChangeMessageVisibilityWithContext(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: aws.Int64(visibilityTimeout),
	})
	if err != nil {
		return fmt.Errorf("changing the visibility of a message of %s: %w", queueURL, err)
	}

	return nil
}

// DeleteMessageWithContext es DeleteMessage respetando la cancelación de ctx.
func DeleteMessageWithContext(ctx context.Context, queueURL string, receiptHandle string) error {
	err := validateInit()
	if err != nil {
		return err
	}

	_, err = sqsClient.DeleteMessageWithContext(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	})
	if err != nil {
		return fmt.Errorf("deleting a message of %s: %w", queueURL, err)
	}

	return nil
}
