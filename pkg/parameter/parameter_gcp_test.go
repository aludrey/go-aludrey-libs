package parameter

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func gcpEnv(t *testing.T, project, region string) {
	t.Setenv("CLOUD_PROVIDER", "gcp")
	t.Setenv("GOOGLE_CLOUD_PROJECT", project)
	t.Setenv("GCP_REGION", region)
	t.Setenv("K_SERVICE", "")
	t.Setenv("PARAMETER_PROVIDER", "")
}

func TestLoadParametersOnGCPUsesParameterManager(t *testing.T) {
	gcpEnv(t, "", "northamerica-south1")
	// The error comes from the GCP loader: SSM was not called.
	assert.ErrorContains(t, LoadParameters("dev", "app"), "GOOGLE_CLOUD_PROJECT")
}

func TestLoadParametersOnGCPOutsideCloudRunUsesTheEnvironment(t *testing.T) {
	gcpEnv(t, "ci-test", "")
	assert.NoError(t, LoadParameters("dev", "app"))
}

func TestLoadParametersOnAWSWithAGcpProject(t *testing.T) {
	gcpEnv(t, "bigquery-project", "")
	t.Setenv("CLOUD_PROVIDER", "aws")
	t.Setenv("UNIT_PARAM_AWS", "")
	useFakeSSM(t, `{"Parameters":[{"Name":"/dev/app/unit_param_aws","Value":"1"}]}`)

	require.NoError(t, LoadParameters("dev", "app"))
	assert.Equal(t, "1", os.Getenv("UNIT_PARAM_AWS"))
}
