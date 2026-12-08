package bigquery

import (
	"context"
	"testing"

	bq "cloud.google.com/go/bigquery"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func validLoadRequest() LoadRequest {
	return LoadRequest{
		SourceURIs: []string{"gs://bucket/dir/file.json"},
		Schema:     Schema{{Name: "ID", Type: bq.StringFieldType}},
		DatasetId:  "dataset",
		TableId:    "table",
	}
}

func TestValidateLoadFromGCSDefaults(t *testing.T) {
	format, mode, err := validateLoadFromGCS(validLoadRequest())

	require.NoError(t, err)
	assert.Equal(t, SOURCE_FORMAT_JSON, format)
	assert.Equal(t, WRITE_APPEND, mode)
}

func TestValidateLoadFromGCSErrors(t *testing.T) {
	tests := []struct {
		name   string
		modify func(*LoadRequest)
		want   error
	}{
		{"no sources", func(r *LoadRequest) { r.SourceURIs = nil }, ErrEmptySourceURIs},
		{"bad source", func(r *LoadRequest) { r.SourceURIs = []string{"s3://bucket/file"} }, ErrInvalidSourceURI},
		{"no dataset", func(r *LoadRequest) { r.DatasetId = "" }, ErrEmptyDatasetID},
		{"no table", func(r *LoadRequest) { r.TableId = "" }, ErrEmptyTableID},
		{"json without schema", func(r *LoadRequest) { r.Schema = nil }, ErrEmptySchema},
		{"unknown format", func(r *LoadRequest) { r.Format = "XML" }, ErrInvalidSourceFormat},
		{"unknown mode", func(r *LoadRequest) { r.WriteMode = "MERGE" }, ErrInvalidWriteMode},
		{"bad partition", func(r *LoadRequest) { r.Partitioning = &Partitioning{Field: "F", Type: "WEEK"} }, ErrInvalidPartitioning},
		{"too many clustering fields", func(r *LoadRequest) { r.ClusteringFields = []string{"a", "b", "c", "d", "e"} }, ErrTooManyClusteringFields},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := validLoadRequest()
			tt.modify(&req)

			_, _, err := validateLoadFromGCS(req)

			assert.ErrorIs(t, err, tt.want)
		})
	}
}

func TestValidateLoadFromGCSSelfDescribingFormatsNeedNoSchema(t *testing.T) {
	for _, format := range []SourceFormat{SOURCE_FORMAT_AVRO, SOURCE_FORMAT_PARQUET} {
		req := validLoadRequest()
		req.Schema = nil
		req.Format = format

		got, _, err := validateLoadFromGCS(req)

		require.NoError(t, err)
		assert.Equal(t, format, got)
	}
}

func TestBuildGCSLoaderConfig(t *testing.T) {
	req := validLoadRequest()
	req.SourceURIs = append(req.SourceURIs, "gs://bucket/dir/other.json")
	req.Partitioning = &Partitioning{Field: "FECHA", Type: PARTITION_DAY}
	req.ClusteringFields = []string{"A", "B"}

	config := buildGCSLoaderConfig(req, SOURCE_FORMAT_JSON, WRITE_TRUNCATE)

	assert.Equal(t, req.SourceURIs, config.source.URIs)
	assert.Equal(t, bq.JSON, config.source.SourceFormat)
	assert.Equal(t, req.Schema, config.source.Schema)
	assert.Equal(t, bq.WriteTruncate, config.writeDisposition)
	assert.Equal(t, bq.CreateIfNeeded, config.createDisposition)
	assert.Equal(t, &bq.TimePartitioning{Field: "FECHA", Type: bq.DayPartitioningType}, config.timePartitioning)
	assert.Equal(t, &bq.Clustering{Fields: []string{"A", "B"}}, config.clustering)
}

func TestBuildGCSLoaderConfigWithoutPartitionNorClustering(t *testing.T) {
	config := buildGCSLoaderConfig(validLoadRequest(), SOURCE_FORMAT_PARQUET, WRITE_APPEND)

	assert.Equal(t, bq.Parquet, config.source.SourceFormat)
	assert.Equal(t, bq.WriteAppend, config.writeDisposition)
	assert.Nil(t, config.timePartitioning)
	assert.Nil(t, config.clustering)
}

func TestDriverConversions(t *testing.T) {
	assert.Equal(t, bq.Avro, toDriverSourceFormat(SOURCE_FORMAT_AVRO))
	assert.Equal(t, bq.JSON, toDriverSourceFormat(SOURCE_FORMAT_JSON))
	assert.Equal(t, bq.WriteEmpty, toDriverWriteDisposition(WRITE_EMPTY))
	assert.Equal(t, bq.WriteAppend, toDriverWriteDisposition(WRITE_APPEND))
}

func TestLoadFromGCSValidation(t *testing.T) {
	c := &client{}

	_, err := c.LoadFromGCS(context.Background(), LoadRequest{})

	assert.ErrorIs(t, err, ErrEmptySourceURIs)
}
