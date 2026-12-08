package notification

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewGoogleChatNotifier(t *testing.T) {
	notifier := NewGoogleChatNotifier("https://chat.googleapis.com/123")

	assert.Equal(t, "https://chat.googleapis.com/123", notifier.(*GoogleChatNotifier).webhookURL)
}

func TestNotify(t *testing.T) {
	var body string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		data, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		body = string(data)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
	}))
	t.Cleanup(server.Close)
	notifier := NewGoogleChatNotifier(server.URL)
	notifier.WithPrefix("Notification from aludrey:")

	err := notifier.Notify("Hello, World!")

	require.NoError(t, err)
	assert.Equal(t, `{"text": "Notification from aludrey: Hello, World!"}`, body)
}

func TestNotifyRejected(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
	}))
	t.Cleanup(server.Close)

	err := NewGoogleChatNotifier(server.URL).Notify("Hello, World!")

	assert.Error(t, err)
}

func TestNotifyWithoutWebhook(t *testing.T) {
	err := NewGoogleChatNotifier("").Notify("Hello, World!")

	assert.Error(t, err)
}

func TestWithPrefix(t *testing.T) {
	notifier := NewGoogleChatNotifier("https://chat.googleapis.com/123")

	notifier.WithPrefix("prefix")

	assert.Equal(t, "prefix", notifier.(*GoogleChatNotifier).prefix)
}
