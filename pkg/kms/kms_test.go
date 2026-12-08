package kms

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// useFakeKMS routes the default HTTP client, which the KMS client uses, to a
// local server for the test. Encrypt answers with the plaintext reversed as
// ciphertext and Decrypt reverses it back; status other than 200 fails both.
func useFakeKMS(t *testing.T, status int) {
	t.Helper()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		request := map[string]string{}
		require.NoError(t, json.Unmarshal(body, &request))
		assert.Equal(t, "alias/test", request["KeyId"])

		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		w.WriteHeader(status)
		if status != http.StatusOK {
			_, err = w.Write([]byte(`{"__type":"NotFoundException","message":"missing key"}`))
			require.NoError(t, err)
			return
		}
		field, answer := "Plaintext", "CiphertextBlob"
		if strings.HasSuffix(r.Header.Get("X-Amz-Target"), ".Decrypt") {
			field, answer = "CiphertextBlob", "Plaintext"
		}
		data, err := base64.StdEncoding.DecodeString(request[field])
		require.NoError(t, err)
		response, err := json.Marshal(map[string]string{answer: base64.StdEncoding.EncodeToString(reverse(data))})
		require.NoError(t, err)
		_, err = w.Write(response)
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	target, err := url.Parse(server.URL)
	require.NoError(t, err)
	previous := http.DefaultClient.Transport
	http.DefaultClient.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
		r.URL.Scheme = target.Scheme
		r.URL.Host = target.Host
		return http.DefaultTransport.RoundTrip(r)
	})
	t.Cleanup(func() { http.DefaultClient.Transport = previous })
	t.Setenv("AWS_ACCESS_KEY_ID", "AKIDTEST")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "SECRETTEST")
	t.Setenv("AWS_SESSION_TOKEN", "")
	t.Setenv("AWS_PROFILE", "")
	t.Setenv("AWS_REGION", "us-east-2")
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func reverse(data []byte) []byte {
	reversed := make([]byte, len(data))
	for i, b := range data {
		reversed[len(data)-1-i] = b
	}
	return reversed
}

func TestEncryptAndDecrypt(t *testing.T) {
	useFakeKMS(t, http.StatusOK)

	ciphertext, err := EncryptWithKMSkey("alias/test", "us-east-2", []byte("HELLO"))
	require.NoError(t, err)
	assert.Equal(t, "OLLEH", string(ciphertext))

	plaintext, err := DecryptWithKMSkey("alias/test", "us-east-2", ciphertext)
	require.NoError(t, err)
	assert.Equal(t, "HELLO", string(plaintext))
}

func TestEncryptAndDecryptErrors(t *testing.T) {
	useFakeKMS(t, http.StatusBadRequest)

	_, err := EncryptWithKMSkey("alias/test", "us-east-2", []byte("HELLO"))
	assert.ErrorContains(t, err, "encrypting")

	_, err = DecryptWithKMSkey("alias/test", "us-east-2", []byte("OLLEH"))
	assert.ErrorContains(t, err, "decrypting")
}
