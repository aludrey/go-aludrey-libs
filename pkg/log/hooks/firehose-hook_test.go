package loggerHooks

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/firehose"
	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type stringer struct{}

func (stringer) String() string { return "stringer" }

// newTestHook builds a hook whose client points at a local server that
// answers with status and keeps every PutRecord request it receives.
func newTestHook(t *testing.T, status int) (*FirehoseHook, *[]map[string]any) {
	t.Helper()

	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		request := map[string]any{}
		require.NoError(t, json.Unmarshal(body, &request))
		requests = append(requests, request)
		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.WriteHeader(status)
		_, err = w.Write([]byte(`{"RecordId":"r1"}`))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	hook, err := NewFireHoseHook(FirehoseHookConfig{
		DefaultStreamName: "default-stream",
		Env:               "dev",
		AppName:           "app",
		AwsRegion:         "us-east-2",
		RequestIdFiledKey: "req",
	})
	require.NoError(t, err)
	sess, err := session.NewSession(&aws.Config{
		Region:      aws.String("us-east-2"),
		Endpoint:    aws.String(server.URL),
		Credentials: credentials.NewStaticCredentials("AKIDTEST", "SECRETTEST", ""),
		MaxRetries:  aws.Int(0),
	})
	require.NoError(t, err)
	hook.client = firehose.New(sess)

	return hook, &requests
}

func newEntry(data logrus.Fields) *logrus.Entry {
	entry := logrus.NewEntry(logrus.New())
	entry.Data = data
	entry.Message = "hello"
	entry.Level = logrus.ErrorLevel
	entry.Time = time.Date(2026, 12, 8, 10, 0, 0, 0, time.UTC)
	return entry
}

func decodeRecord(t *testing.T, request map[string]any) map[string]any {
	t.Helper()

	encoded := request["Record"].(map[string]any)["Data"].(string)
	raw, err := base64.StdEncoding.DecodeString(encoded)
	require.NoError(t, err)
	record := map[string]any{}
	require.NoError(t, json.Unmarshal(raw, &record))
	return record
}

func TestNewFireHoseHookDefaults(t *testing.T) {
	hook, err := NewFireHoseHook(FirehoseHookConfig{AwsRegion: "us-east-2"})

	require.NoError(t, err)
	assert.Equal(t, defaultLevels, hook.Levels())
	assert.NotNil(t, hook.config.IgnoreFields)
	assert.NotNil(t, hook.config.Filters)
}

func TestSetLevels(t *testing.T) {
	hook, _ := newTestHook(t, http.StatusOK)

	hook.SetLevels([]logrus.Level{logrus.DebugLevel})

	assert.Equal(t, []logrus.Level{logrus.DebugLevel}, hook.Levels())
}

func TestFireSendsTheRecord(t *testing.T) {
	hook, requests := newTestHook(t, http.StatusOK)
	hook.AddIgnore("secret")
	hook.AddFilter("card", func(any) any { return "****" })

	err := hook.Fire(newEntry(logrus.Fields{
		"req":     "abc",
		"secret":  "hidden",
		"card":    "4111",
		"failure": errors.New("boom"),
		"named":   stringer{},
	}))

	require.NoError(t, err)
	require.Len(t, *requests, 1)
	assert.Equal(t, "default-stream", (*requests)[0]["DeliveryStreamName"])
	record := decodeRecord(t, (*requests)[0])
	assert.Equal(t, "abc", record["request_id"])
	assert.Equal(t, "app", record["app"])
	assert.Equal(t, "dev", record["env"])
	assert.Equal(t, "hello", record["message"])
	assert.Equal(t, "error", record["level"])
	assert.Equal(t, "****", record["card"])
	assert.Equal(t, "boom", record["failure"])
	assert.Equal(t, "stringer", record["named"])
	assert.NotContains(t, record, "secret")
	assert.NotEmpty(t, record["caller"])
}

func TestFireUsesTheEntryStreamName(t *testing.T) {
	hook, requests := newTestHook(t, http.StatusOK)

	err := hook.Fire(newEntry(logrus.Fields{"stream_name": "other-stream"}))

	require.NoError(t, err)
	assert.Equal(t, "other-stream", (*requests)[0]["DeliveryStreamName"])
}

func TestFireAddsANewLine(t *testing.T) {
	hook, _ := newTestHook(t, http.StatusOK)
	hook.AddNewLine(true)

	data, err := hook.getData(newEntry(logrus.Fields{}))

	require.NoError(t, err)
	assert.Equal(t, byte('\n'), data[len(data)-1])
}

func TestFireReturnsTheError(t *testing.T) {
	hook, _ := newTestHook(t, http.StatusInternalServerError)

	err := hook.Fire(newEntry(logrus.Fields{}))

	assert.Error(t, err)
}

func TestFireAsyncReturnsNoError(t *testing.T) {
	hook, _ := newTestHook(t, http.StatusInternalServerError)
	hook.Async()

	err := hook.Fire(newEntry(logrus.Fields{}))

	assert.NoError(t, err)
}

func TestFireRejectsAnEntryThatCannotBeEncoded(t *testing.T) {
	hook, requests := newTestHook(t, http.StatusOK)

	err := hook.Fire(newEntry(logrus.Fields{"channel": make(chan int)}))

	assert.ErrorContains(t, err, "encoding the log entry")
	assert.Empty(t, *requests)
}
