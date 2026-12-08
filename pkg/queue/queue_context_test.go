package queue

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/sqs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useFakeSQS points the package client at a local server for the test and
// returns the JSON body of every request it receives.
func useFakeSQS(t *testing.T, status int, response string) *[]map[string]any {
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

	previous := sqsClient
	sqsClient = sqs.New(sess)
	t.Cleanup(func() { sqsClient = previous })

	return &requests
}

const errorResponse = `{"__type":"com.amazonaws.sqs#QueueDoesNotExist","message":"NonExistentQueue"}`

func TestReceiveMessagesSendsTheOptions(t *testing.T) {
	requests := useFakeSQS(t, http.StatusOK, `{"Messages":[{"MessageId":"m1","ReceiptHandle":"r1","Body":"hello","MD5OfBody":"5d41402abc4b2a76b9719d911017c592"}]}`)

	messages, err := ReceiveMessages(context.Background(), "https://sqs/queue", ReceiveOptions{MaxNumberOfMessages: 10, VisibilityTimeout: 0, WaitTimeSeconds: 2})

	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, "hello", aws.StringValue(messages[0].Body))
	require.Len(t, *requests, 1)
	assert.Equal(t, "ReceiveMessage", (*requests)[0]["Action"])
	assert.EqualValues(t, 10, (*requests)[0]["MaxNumberOfMessages"])
	assert.EqualValues(t, 0, (*requests)[0]["VisibilityTimeout"])
	assert.EqualValues(t, 2, (*requests)[0]["WaitTimeSeconds"])
}

func TestReceiveMessagesError(t *testing.T) {
	useFakeSQS(t, http.StatusBadRequest, errorResponse)

	_, err := ReceiveMessages(context.Background(), "https://sqs/queue", ReceiveOptions{MaxNumberOfMessages: 1})

	assert.ErrorContains(t, err, "NonExistentQueue")
}

func TestReceiveMessagesHonoursACancelledContext(t *testing.T) {
	requests := useFakeSQS(t, http.StatusOK, `{}`)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := ReceiveMessages(ctx, "https://sqs/queue", ReceiveOptions{MaxNumberOfMessages: 1})

	assert.Error(t, err)
	assert.Empty(t, *requests)
}

func TestApproximateMessageCount(t *testing.T) {
	useFakeSQS(t, http.StatusOK, `{"Attributes":{"ApproximateNumberOfMessages":"42"}}`)

	count, err := ApproximateMessageCount(context.Background(), "https://sqs/queue")

	require.NoError(t, err)
	assert.Equal(t, int64(42), count)
}

func TestApproximateMessageCountInvalidValue(t *testing.T) {
	useFakeSQS(t, http.StatusOK, `{"Attributes":{"ApproximateNumberOfMessages":"x"}}`)

	_, err := ApproximateMessageCount(context.Background(), "https://sqs/queue")

	assert.ErrorContains(t, err, "invalid approximate message count")
}

func TestApproximateMessageCountError(t *testing.T) {
	useFakeSQS(t, http.StatusBadRequest, errorResponse)

	_, err := ApproximateMessageCount(context.Background(), "https://sqs/queue")

	assert.Error(t, err)
}

func TestChangeMessageVisibility(t *testing.T) {
	requests := useFakeSQS(t, http.StatusOK, `{}`)

	err := ChangeMessageVisibility(context.Background(), "https://sqs/queue", "r1", 30)

	require.NoError(t, err)
	assert.Equal(t, "ChangeMessageVisibility", (*requests)[0]["Action"])
	assert.Equal(t, "r1", (*requests)[0]["ReceiptHandle"])
	assert.EqualValues(t, 30, (*requests)[0]["VisibilityTimeout"])
}

func TestChangeMessageVisibilityError(t *testing.T) {
	useFakeSQS(t, http.StatusBadRequest, errorResponse)

	assert.Error(t, ChangeMessageVisibility(context.Background(), "https://sqs/queue", "r1", 30))
}

func TestDeleteMessageWithContext(t *testing.T) {
	requests := useFakeSQS(t, http.StatusOK, `{}`)

	err := DeleteMessageWithContext(context.Background(), "https://sqs/queue", "r1")

	require.NoError(t, err)
	assert.Equal(t, "DeleteMessage", (*requests)[0]["Action"])
}

func TestDeleteMessageWithContextError(t *testing.T) {
	useFakeSQS(t, http.StatusBadRequest, errorResponse)

	assert.Error(t, DeleteMessageWithContext(context.Background(), "https://sqs/queue", "r1"))
}
