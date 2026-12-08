package secret

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetSecretError(t *testing.T) {
	secret, err := GetSecretValue("dev", "aludrey-app-test", "test-secret", "us-east-1")

	assert.True(t, secret == "")
	assert.NotNil(t, err)
}
