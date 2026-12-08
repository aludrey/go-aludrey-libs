package factory

import (
	"testing"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewAws(t *testing.T) {
	provider, err := New(Config{Cloud: commons.CLOUD_AWS, AwsRegion: "us-east-2"})

	require.NoError(t, err)
	assert.NotNil(t, provider)
}

func TestNewGcpWithInvalidCredentials(t *testing.T) {
	_, err := New(Config{Cloud: commons.CLOUD_GCP})

	assert.Error(t, err)
}

func TestNewUnsupportedCloud(t *testing.T) {
	_, err := New(Config{Cloud: "AZURE"})

	assert.ErrorIs(t, err, commons.ErrUnsupportedCloud)
}
