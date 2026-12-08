package bigquery

import (
	"errors"
	"fmt"

	bq "cloud.google.com/go/bigquery"
)

// Carga de archivos de Cloud Storage en tablas de BigQuery con schema tipado.
// A diferencia de LoadCSVFromGCS (todas las columnas STRING, siempre en una
// tabla nueva), acá quien llama define el schema, cómo se escribe en una
// tabla existente, la partición y el clustering. Las funciones de este archivo
// son puras (sin red); la ejecución contra GCP vive en loader.go.

var (
	// ErrEmptySourceURIs se devuelve cuando la carga no indica ningún archivo.
	ErrEmptySourceURIs = errors.New("bigquery: at least one source URI is required")
	// ErrInvalidSourceFormat se devuelve con un formato de origen no soportado.
	ErrInvalidSourceFormat = errors.New("bigquery: source format must be NEWLINE_DELIMITED_JSON, AVRO or PARQUET")
	// ErrEmptySchema se devuelve cuando una carga JSON no trae schema.
	ErrEmptySchema = errors.New("bigquery: a schema is required for JSON loads")
	// ErrInvalidWriteMode se devuelve con un modo de escritura desconocido.
	ErrInvalidWriteMode = errors.New("bigquery: write mode must be APPEND, TRUNCATE or EMPTY")
	// ErrInvalidPartitioning se devuelve con una partición sin tipo válido.
	ErrInvalidPartitioning = errors.New("bigquery: partitioning type must be HOUR, DAY, MONTH or YEAR")
	// ErrTooManyClusteringFields se devuelve con más de cuatro columnas de
	// clustering, el máximo de BigQuery.
	ErrTooManyClusteringFields = errors.New("bigquery: at most 4 clustering fields are allowed")
)

// maxClusteringFields es el máximo de columnas de clustering de BigQuery.
const maxClusteringFields = 4

// SourceFormat es el formato de los archivos de una carga.
type SourceFormat string

const (
	// SourceFormatJSON es JSON delimitado por líneas (NDJSON): un objeto por
	// línea, con las claves igual a las columnas sin distinguir mayúsculas.
	SourceFormatJSON    SourceFormat = "NEWLINE_DELIMITED_JSON"
	SourceFormatAvro    SourceFormat = "AVRO"
	SourceFormatParquet SourceFormat = "PARQUET"
)

// WriteMode indica qué hace la carga con los datos que la tabla ya tiene.
type WriteMode string

const (
	// WriteAppend agrega las filas a las existentes.
	WriteAppend WriteMode = "APPEND"
	// WriteTruncate reemplaza el contenido de la tabla por el del archivo.
	WriteTruncate WriteMode = "TRUNCATE"
	// WriteEmpty falla si la tabla ya tiene datos.
	WriteEmpty WriteMode = "EMPTY"
)

// PartitionType es la granularidad de una partición por tiempo.
type PartitionType string

const (
	PartitionHour  PartitionType = "HOUR"
	PartitionDay   PartitionType = "DAY"
	PartitionMonth PartitionType = "MONTH"
	PartitionYear  PartitionType = "YEAR"
)

// Partitioning particiona la tabla por tiempo. Field vacío particiona por
// la hora de ingesta; si no, por esa columna DATE, DATETIME o TIMESTAMP.
type Partitioning struct {
	Field string
	Type  PartitionType
}

// LoadRequest describe la carga de archivos de Cloud Storage en una tabla.
type LoadRequest struct {
	// SourceURIs son los archivos, con formato gs://<bucket>/<object>; se
	// admite un comodín (*) en el nombre del objeto.
	SourceURIs []string
	// Format de los archivos. Vacío significa SourceFormatJSON.
	Format SourceFormat
	// Schema de la tabla. Obligatorio para JSON; Avro y Parquet lo traen
	// en el archivo y si se indica tiene que coincidir.
	Schema Schema
	// DatasetID y TableID de la tabla destino; se crea si no existe.
	DatasetID string
	TableID   string
	// WriteMode sobre una tabla con datos. Vacío significa WriteAppend.
	WriteMode WriteMode
	// Partitioning de la tabla; sólo se aplica al crearla o al reemplazarla.
	Partitioning *Partitioning
	// ClusteringFields de la tabla (hasta cuatro); igual que Partitioning.
	ClusteringFields []string
	// JobID opcional: con un ID fijo un reintento de la misma carga choca con
	// el job anterior en lugar de duplicarla. Vacío deja que BigQuery lo genere.
	JobID string
	// Labels que se adjuntan al job.
	Labels map[string]string
	// Location del job; vacío la resuelve BigQuery por la del dataset.
	Location string
}

// validateLoadFromGCS chequea el pedido y devuelve el formato y el modo
// resueltos.
func validateLoadFromGCS(req LoadRequest) (SourceFormat, WriteMode, error) {
	if len(req.SourceURIs) == 0 {
		return "", "", ErrEmptySourceURIs
	}
	for _, uri := range req.SourceURIs {
		if _, _, err := parseGCSURI(uri); err != nil {
			return "", "", err
		}
	}
	if req.DatasetID == "" {
		return "", "", ErrEmptyDatasetID
	}
	if req.TableID == "" {
		return "", "", ErrEmptyTableID
	}

	format := req.Format
	if format == "" {
		format = SourceFormatJSON
	}
	switch format {
	case SourceFormatJSON:
		if len(req.Schema) == 0 {
			return "", "", ErrEmptySchema
		}
	case SourceFormatAvro, SourceFormatParquet:
	default:
		return "", "", fmt.Errorf("%w: %q", ErrInvalidSourceFormat, format)
	}

	mode := req.WriteMode
	if mode == "" {
		mode = WriteAppend
	}
	switch mode {
	case WriteAppend, WriteTruncate, WriteEmpty:
	default:
		return "", "", fmt.Errorf("%w: %q", ErrInvalidWriteMode, mode)
	}

	if req.Partitioning != nil {
		switch req.Partitioning.Type {
		case PartitionHour, PartitionDay, PartitionMonth, PartitionYear:
		default:
			return "", "", fmt.Errorf("%w: %q", ErrInvalidPartitioning, req.Partitioning.Type)
		}
	}
	if len(req.ClusteringFields) > maxClusteringFields {
		return "", "", ErrTooManyClusteringFields
	}

	return format, mode, nil
}

// gcsLoaderConfig arma la configuración del driver para la carga.
type gcsLoaderConfig struct {
	source            *bq.GCSReference
	writeDisposition  bq.TableWriteDisposition
	timePartitioning  *bq.TimePartitioning
	clustering        *bq.Clustering
	createDisposition bq.TableCreateDisposition
}

func buildGCSLoaderConfig(req LoadRequest, format SourceFormat, mode WriteMode) gcsLoaderConfig {
	source := bq.NewGCSReference(req.SourceURIs...)
	source.SourceFormat = toDriverSourceFormat(format)
	source.Schema = req.Schema

	config := gcsLoaderConfig{
		source:            source,
		writeDisposition:  toDriverWriteDisposition(mode),
		createDisposition: bq.CreateIfNeeded,
	}
	if req.Partitioning != nil {
		config.timePartitioning = &bq.TimePartitioning{
			Field: req.Partitioning.Field,
			Type:  bq.TimePartitioningType(req.Partitioning.Type),
		}
	}
	if len(req.ClusteringFields) > 0 {
		config.clustering = &bq.Clustering{Fields: req.ClusteringFields}
	}
	return config
}

func toDriverSourceFormat(format SourceFormat) bq.DataFormat {
	switch format {
	case SourceFormatAvro:
		return bq.Avro
	case SourceFormatParquet:
		return bq.Parquet
	default:
		return bq.JSON
	}
}

func toDriverWriteDisposition(mode WriteMode) bq.TableWriteDisposition {
	switch mode {
	case WriteTruncate:
		return bq.WriteTruncate
	case WriteEmpty:
		return bq.WriteEmpty
	default:
		return bq.WriteAppend
	}
}
