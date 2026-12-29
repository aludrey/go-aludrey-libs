package commons

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetectCloud(t *testing.T) {
	tests := []struct {
		name, provider, project string
		want                    Cloud
	}{
		{"no variables means AWS", "", "", CLOUD_AWS},
		{"GCP project", "", "test-project", CLOUD_GCP},
		{"explicit gcp", "gcp", "", CLOUD_GCP},
		{"explicit aws wins over the project", "aws", "test-project", CLOUD_AWS},
		{"ignores case and spaces", " GCP ", "", CLOUD_GCP},
		{"unknown value falls back to the project", "azure", "test-project", CLOUD_GCP},
		{"unknown value without a project means AWS", "azure", "", CLOUD_AWS},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("CLOUD_PROVIDER", tt.provider)
			t.Setenv("GOOGLE_CLOUD_PROJECT", tt.project)
			assert.Equal(t, tt.want, DetectCloud())
			assert.Equal(t, tt.project, GcpProjectId())
		})
	}
}
