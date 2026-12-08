package queue

import (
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

const errorResponse = `{"__type":"com.amazonaws.sqs#QueueDoesNotExist","message":"missing"}`

// useFakeSQS points the package client at a local server that answers every
// operation with status and the response configured for it.
func useFakeSQS(t *testing.T, status int, responses map[string]string) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/x-amz-json-1.0")
		w.WriteHeader(status)
		response := errorResponse
		if status == http.StatusOK {
			response = responses[strings.TrimPrefix(r.Header.Get("X-Amz-Target"), "AmazonSQS.")]
		}
		_, err := w.Write([]byte(response))
		require.NoError(t, err)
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
}

func TestCreateSQSClient(t *testing.T) {
	previous := sqsClient
	sqsClient = nil
	t.Cleanup(func() { sqsClient = previous })

	require.NoError(t, validateInit())
	assert.NotNil(t, sqsClient)
}

func TestLegacyFunctions(t *testing.T) {
	useFakeSQS(t, http.StatusOK, map[string]string{
		"SendMessage":        `{"MessageId":"m1","MD5OfMessageBody":"5d41402abc4b2a76b9719d911017c592"}`,
		"ReceiveMessage":     `{"Messages":[{"MessageId":"m1","ReceiptHandle":"r1","Body":"hello","MD5OfBody":"5d41402abc4b2a76b9719d911017c592"}]}`,
		"DeleteMessage":      `{}`,
		"GetQueueAttributes": `{"Attributes":{"ApproximateNumberOfMessages":"3"}}`,
		"GetQueueUrl":        `{"QueueUrl":"https://sqs/queue"}`,
	})

	require.NoError(t, SendMessage("https://sqs/queue", "hello", 0))

	messages, err := GetMessages("https://sqs/queue", 1, 10)
	require.NoError(t, err)
	require.Len(t, messages, 1)
	assert.Equal(t, "hello", aws.StringValue(messages[0].Body))

	require.NoError(t, DeleteMessage("https://sqs/queue", "r1"))

	count, err := GetMessagesAvailable("https://sqs/queue")
	require.NoError(t, err)
	assert.Equal(t, int64(3), count)

	url, err := GetQueueURL("queue")
	require.NoError(t, err)
	assert.Equal(t, "https://sqs/queue", url)
}

func TestLegacyFunctionsErrors(t *testing.T) {
	useFakeSQS(t, http.StatusBadRequest, nil)

	assert.Error(t, SendMessage("https://sqs/queue", "hello", 0))
	_, err := GetMessages("https://sqs/queue", 1, 10)
	assert.Error(t, err)
	assert.Error(t, DeleteMessage("https://sqs/queue", "r1"))
	_, err = GetMessagesAvailable("https://sqs/queue")
	assert.Error(t, err)
	_, err = GetQueueURL("queue")
	assert.Error(t, err)
}

func TestGetMessagesAvailableInvalidCount(t *testing.T) {
	useFakeSQS(t, http.StatusOK, map[string]string{
		"GetQueueAttributes": `{"Attributes":{"ApproximateNumberOfMessages":"x"}}`,
	})

	_, err := GetMessagesAvailable("https://sqs/queue")

	assert.Error(t, err)
}
