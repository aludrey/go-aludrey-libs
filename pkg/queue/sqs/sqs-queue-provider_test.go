package sqs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aludrey/go-aludrey-libs/pkg/queue"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/sqs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// newFakeProvider builds a provider over a local server and returns the
// JSON body of every request it receives.
func newFakeProvider(t *testing.T, status int, response string) (queue.QueueProvider, *[]map[string]any) {
	t.Helper()

	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		values := map[string]any{}
		require.NoError(t, json.Unmarshal(body, &values))
		values["Action"] = strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "AmazonSQS.")
		requests = append(requests, values)

		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(response))
	}))
	t.Cleanup(server.Close)

	sess, err := session.NewSession(&aws.Config{
		Region:      aws.String("us-east-2"),
		Endpoint:    aws.String(server.URL),
		Credentials: credentials.NewStaticCredentials("AKIDTEST", "SECRETTEST", ""),
		MaxRetries:  aws.Int(0),
	})
	require.NoError(t, err)

	return NewSQSQueueProviderWithClient(sqs.New(sess)), &requests
}

const errorResponse = `{"__type":"com.amazonaws.sqs#QueueDoesNotExist","message":"NonExistentQueue"}`

func TestReceiveMessagesSendsTheOptions(t *testing.T) {
	provider, requests := newFakeProvider(t, http.StatusOK, `{"Messages":[{"MessageId":"m1","ReceiptHandle":"r1","Body":"hello","MD5OfBody":"5d41402abc4b2a76b9719d911017c592"}]}`)

	messages, err := provider.ReceiveMessages(context.Background(), "https://sqs/queue", queue.ReceiveOptions{MaxNumberOfMessages: 10, VisibilityTimeout: 0, WaitTimeSeconds: 2})

	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, "hello", messages[0].Body)
	require.Len(t, *requests, 1)
	assert.Equal(t, "ReceiveMessage", (*requests)[0]["Action"])
	assert.EqualValues(t, 10, (*requests)[0]["MaxNumberOfMessages"])
	assert.EqualValues(t, 0, (*requests)[0]["VisibilityTimeout"])
	assert.EqualValues(t, 2, (*requests)[0]["WaitTimeSeconds"])
}

func TestReceiveMessagesError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	_, err := provider.ReceiveMessages(context.Background(), "https://sqs/queue", queue.ReceiveOptions{MaxNumberOfMessages: 1})

	assert.ErrorContains(t, err, "NonExistentQueue")
}

func TestReceiveMessagesHonoursACancelledContext(t *testing.T) {
	provider, requests := newFakeProvider(t, http.StatusOK, `{}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := provider.ReceiveMessages(ctx, "https://sqs/queue", queue.ReceiveOptions{MaxNumberOfMessages: 1})

	assert.Error(t, err)
	assert.Empty(t, *requests)
}

func TestApproximateMessageCount(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusOK, `{"Attributes":{"ApproximateNumberOfMessages":"42"}}`)

	count, err := provider.ApproximateMessageCount(context.Background(), "https://sqs/queue")

	require.NoError(t, err)
	assert.Equal(t, int64(42), count)
}

func TestApproximateMessageCountInvalidValue(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusOK, `{"Attributes":{"ApproximateNumberOfMessages":"x"}}`)

	_, err := provider.ApproximateMessageCount(context.Background(), "https://sqs/queue")

	assert.ErrorIs(t, err, queue.ErrInvalidMessageCount)
}

func TestApproximateMessageCountError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	_, err := provider.ApproximateMessageCount(context.Background(), "https://sqs/queue")

	assert.Error(t, err)
}

func TestChangeMessageVisibility(t *testing.T) {
	provider, requests := newFakeProvider(t, http.StatusOK, `{}`)

	err := provider.ChangeMessageVisibility(context.Background(), "https://sqs/queue", "r1", 30)

	require.NoError(t, err)
	assert.Equal(t, "ChangeMessageVisibility", (*requests)[0]["Action"])
	assert.Equal(t, "r1", (*requests)[0]["ReceiptHandle"])
	assert.EqualValues(t, 30, (*requests)[0]["VisibilityTimeout"])
}

func TestChangeMessageVisibilityError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	assert.Error(t, provider.ChangeMessageVisibility(context.Background(), "https://sqs/queue", "r1", 30))
}

func TestDeleteMessage(t *testing.T) {
	provider, requests := newFakeProvider(t, http.StatusOK, `{}`)

	err := provider.DeleteMessage(context.Background(), "https://sqs/queue", "r1")

	require.NoError(t, err)
	assert.Equal(t, "DeleteMessage", (*requests)[0]["Action"])
}

func TestDeleteMessageError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	assert.Error(t, provider.DeleteMessage(context.Background(), "https://sqs/queue", "r1"))
}

func TestSendMessage(t *testing.T) {
	provider, requests := newFakeProvider(t, http.StatusOK, `{"MessageId":"m1","MD5OfMessageBody":"5d41402abc4b2a76b9719d911017c592"}`)

	err := provider.SendMessage(context.Background(), "https://sqs/queue", "hello", 5)

	require.NoError(t, err)
	assert.Equal(t, "SendMessage", (*requests)[0]["Action"])
	assert.Equal(t, "hello", (*requests)[0]["MessageBody"])
	assert.EqualValues(t, 5, (*requests)[0]["DelaySeconds"])
}

func TestSendMessageError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	assert.Error(t, provider.SendMessage(context.Background(), "https://sqs/queue", "hello", 0))
}

func TestQueueURL(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusOK, `{"QueueUrl":"https://sqs/queue"}`)

	url, err := provider.QueueURL(context.Background(), "queue")

	require.NoError(t, err)
	assert.Equal(t, "https://sqs/queue", url)
}

func TestQueueURLError(t *testing.T) {
	provider, _ := newFakeProvider(t, http.StatusBadRequest, errorResponse)

	_, err := provider.QueueURL(context.Background(), "queue")

	assert.Error(t, err)
}

func TestNewSQSQueueProvider(t *testing.T) {
	provider, err := NewSQSQueueProvider("us-east-2")

	require.NoError(t, err)
	assert.NotNil(t, provider)
}
