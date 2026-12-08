package sqs

import (
	"context"
	"fmt"
	"strconv"

	"github.com/aludrey/go-aludrey-libs/pkg/queue"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/sqs"
	"github.com/aws/aws-sdk-go/service/sqs/sqsiface"
)

type sqsQueueProvider struct {
	client sqsiface.SQSAPI
}

// NewSQSQueueProvider devuelve la cola de SQS de la región. La sesión toma
// las credenciales de la cadena por defecto del SDK.
func NewSQSQueueProvider(region string) (queue.QueueProvider, error) {
	sess, err := session.NewSession(&aws.Config{Region: aws.String(region)})
	if err != nil {
		return nil, fmt.Errorf("creating the SQS session: %w", err)
	}

	return NewSQSQueueProviderWithClient(sqs.New(sess)), nil
}

// NewSQSQueueProviderWithClient usa un cliente ya configurado (endpoint,
// reintentos o un fake en los tests).
func NewSQSQueueProviderWithClient(client sqsiface.SQSAPI) queue.QueueProvider {
	return &sqsQueueProvider{client: client}
}

func (p *sqsQueueProvider) QueueURL(ctx context.Context, queueName string) (string, error) {
	result, err := p.client.GetQueueUrlWithContext(ctx, &sqs.GetQueueUrlInput{
		QueueName: aws.String(queueName),
	})
	if err != nil {
		return "", fmt.Errorf("resolving the URL of %s: %w", queueName, err)
	}

	return aws.StringValue(result.QueueUrl), nil
}

func (p *sqsQueueProvider) SendMessage(ctx context.Context, queueURL string, body string, delaySeconds int64) error {
	_, err := p.client.SendMessageWithContext(ctx, &sqs.SendMessageInput{
		QueueUrl:     aws.String(queueURL),
		MessageBody:  aws.String(body),
		DelaySeconds: aws.Int64(delaySeconds),
	})
	if err != nil {
		return fmt.Errorf("sending a message to %s: %w", queueURL, err)
	}

	return nil
}

func (p *sqsQueueProvider) ReceiveMessages(ctx context.Context, queueURL string, opts queue.ReceiveOptions) ([]queue.Message, error) {
	result, err := p.client.ReceiveMessageWithContext(ctx, &sqs.ReceiveMessageInput{
		QueueUrl:            aws.String(queueURL),
		MaxNumberOfMessages: aws.Int64(opts.MaxNumberOfMessages),
		VisibilityTimeout:   aws.Int64(opts.VisibilityTimeout),
		WaitTimeSeconds:     aws.Int64(opts.WaitTimeSeconds),
		AttributeNames:      aws.StringSlice([]string{sqs.QueueAttributeNameAll}),
	})
	if err != nil {
		return nil, fmt.Errorf("receiving messages from %s: %w", queueURL, err)
	}

	messages := make([]queue.Message, 0, len(result.Messages))
	for _, message := range result.Messages {
		messages = append(messages, toMessage(message))
	}

	return messages, nil
}

func (p *sqsQueueProvider) ApproximateMessageCount(ctx context.Context, queueURL string) (int64, error) {
	result, err := p.client.GetQueueAttributesWithContext(ctx, &sqs.GetQueueAttributesInput{
		QueueUrl:       aws.String(queueURL),
		AttributeNames: aws.StringSlice([]string{sqs.QueueAttributeNameApproximateNumberOfMessages}),
	})
	if err != nil {
		return 0, fmt.Errorf("reading the attributes of %s: %w", queueURL, err)
	}

	value := aws.StringValue(result.Attributes[sqs.QueueAttributeNameApproximateNumberOfMessages])
	count, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%w: %q", queue.ErrInvalidMessageCount, value)
	}

	return count, nil
}

func (p *sqsQueueProvider) ChangeMessageVisibility(ctx context.Context, queueURL string, receiptHandle string, visibilityTimeout int64) error {
	_, err := p.client.ChangeMessageVisibilityWithContext(ctx, &sqs.ChangeMessageVisibilityInput{
		QueueUrl:          aws.String(queueURL),
		ReceiptHandle:     aws.String(receiptHandle),
		VisibilityTimeout: aws.Int64(visibilityTimeout),
	})
	if err != nil {
		return fmt.Errorf("changing the visibility of a message of %s: %w", queueURL, err)
	}

	return nil
}

func (p *sqsQueueProvider) DeleteMessage(ctx context.Context, queueURL string, receiptHandle string) error {
	_, err := p.client.DeleteMessageWithContext(ctx, &sqs.DeleteMessageInput{
		QueueUrl:      aws.String(queueURL),
		ReceiptHandle: aws.String(receiptHandle),
	})
	if err != nil {
		return fmt.Errorf("deleting a message of %s: %w", queueURL, err)
	}

	return nil
}

func toMessage(message *sqs.Message) queue.Message {
	return queue.Message{
		MessageId:     aws.StringValue(message.MessageId),
		Body:          aws.StringValue(message.Body),
		ReceiptHandle: aws.StringValue(message.ReceiptHandle),
		Attributes:    aws.StringValueMap(message.Attributes),
	}
}
