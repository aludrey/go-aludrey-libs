package secret

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestGetSecretValueE2E(t *testing.T) {
	secret, err := GetSecretValue("dev", "aludrey-app-test", "test-secret", "us-east-2")

	assert.NoError(t, err)
	assert.NotEmpty(t, secret)
}
