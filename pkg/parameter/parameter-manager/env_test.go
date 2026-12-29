package parametermanager

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setEnv(t *testing.T, source, project, region, service string) {
	t.Setenv("PARAMETER_PROVIDER", source)
	t.Setenv("CLOUD_PROVIDER", "")
	t.Setenv("GOOGLE_CLOUD_PROJECT", project)
	t.Setenv("GCP_REGION", region)
	t.Setenv("K_SERVICE", service)
}

func TestFromEnv(t *testing.T) {
	setEnv(t, "", "p", "r", "")
	provider, err := FromEnv()
	require.NoError(t, err)
	assert.Equal(t, "p", provider.projectId)
	assert.Equal(t, "r", provider.region)
	assert.False(t, provider.envOnly)

	setEnv(t, "", "", "r", "")
	_, err = FromEnv()
	assert.ErrorContains(t, err, "GOOGLE_CLOUD_PROJECT")

	setEnv(t, "vault", "p", "r", "")
	_, err = FromEnv()
	assert.ErrorContains(t, err, "vault")
}

func TestFromEnvWithOnlyTheEnvironment(t *testing.T) {
	setEnv(t, "env", "p", "r", "app")
	provider, err := FromEnv()
	require.NoError(t, err)
	assert.NoError(t, provider.Load(context.Background(), "dev", "app"))

	setEnv(t, "", "ci-test", "", "") // CI: a project, but no region and no Cloud Run
	provider, err = FromEnv()
	require.NoError(t, err)
	assert.NoError(t, provider.Load(context.Background(), "dev", "app"))
}

func TestFromEnvReadsTheRegionOnCloudRun(t *testing.T) {
	status := http.StatusOK
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/computeMetadata/v1/instance/region", r.URL.Path)
		w.WriteHeader(status)
		_, err := w.Write([]byte("projects/123/regions/northamerica-south1"))
		assert.NoError(t, err)
	}))
	defer server.Close()
	t.Setenv("GCE_METADATA_HOST", strings.TrimPrefix(server.URL, "http://"))
	setEnv(t, "", "p", "", "app")

	provider, err := FromEnv()
	require.NoError(t, err)
	assert.Equal(t, "northamerica-south1", provider.region)

	status = http.StatusNotFound
	_, err = FromEnv()
	assert.ErrorContains(t, err, "metadata server")
}
