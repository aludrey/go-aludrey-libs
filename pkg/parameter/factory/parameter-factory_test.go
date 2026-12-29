package factory

import (
	"context"
	"testing"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	parametermanager "github.com/aludrey/go-aludrey-libs/pkg/parameter/parameter-manager"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeSSM struct{}

func (fakeSSM) Load(context.Context, string, string) error { return nil }

func setGcpEnv(t *testing.T, project string) {
	t.Helper()
	t.Setenv("PARAMETER_PROVIDER", "")
	t.Setenv("GCP_REGION", "northamerica-south1")
	t.Setenv("GOOGLE_CLOUD_PROJECT", project)
}

func TestNew(t *testing.T) {
	setGcpEnv(t, "test-project")

	provider, err := New(commons.CLOUD_AWS, fakeSSM{})
	require.NoError(t, err)
	assert.IsType(t, fakeSSM{}, provider)

	provider, err = New(commons.CLOUD_GCP, fakeSSM{})
	require.NoError(t, err)
	assert.IsType(t, &parametermanager.ParameterManagerProvider{}, provider)
}

func TestNewErrors(t *testing.T) {
	setGcpEnv(t, "")

	provider, err := New(commons.CLOUD_GCP, fakeSSM{})
	assert.ErrorContains(t, err, "GOOGLE_CLOUD_PROJECT")
	assert.Nil(t, provider)

	provider, err = New("AZURE", fakeSSM{})
	assert.ErrorIs(t, err, commons.ErrUnsupportedCloud)
	assert.Nil(t, provider)
}
