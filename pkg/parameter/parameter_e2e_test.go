package parameter

import (
	"fmt"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Lee los parámetros de /dev/app_unit_test, que tiene PORT_APP=8080 y
// PORT_APP_1 a PORT_APP_12=8081: más de una página de GetParametersByPath.
func TestLoadParametersE2E(t *testing.T) {
	names := []string{"PORT_APP"}
	for i := 1; i <= 12; i++ {
		names = append(names, fmt.Sprintf("PORT_APP_%d", i))
	}
	for _, name := range names {
		require.NoError(t, os.Unsetenv(name))
	}

	err := LoadParameters("dev", "app_unit_test")

	require.NoError(t, err)
	assert.Equal(t, "8080", os.Getenv("PORT_APP"))
	for _, name := range names[1:] {
		assert.Equal(t, "8081", os.Getenv(name), name)
	}
	assert.Empty(t, os.Getenv("PORT_APP_13"))
}
