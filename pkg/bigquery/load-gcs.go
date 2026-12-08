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

// SourceFormat es el formato de los archivos de una carga.
type SourceFormat string

// WriteMode indica qué hace la carga con los datos que la tabla ya tiene.
type WriteMode string

// PartitionType es la granularidad de una partición por tiempo.
type PartitionType string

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
	// Format de los archivos. Vacío significa SOURCE_FORMAT_JSON.
	Format SourceFormat
	// Schema de la tabla. Obligatorio para JSON; Avro y Parquet lo traen
	// en el archivo y si se indica tiene que coincidir.
	Schema Schema
	// DatasetId y TableId de la tabla destino; se crea si no existe.
	DatasetId string
	TableId   string
	// WriteMode sobre una tabla con datos. Vacío significa WRITE_APPEND.
	WriteMode WriteMode
	// Partitioning de la tabla; sólo se aplica al crearla o al reemplazarla.
	Partitioning *Partitioning
	// ClusteringFields de la tabla (hasta cuatro); igual que Partitioning.
	ClusteringFields []string
	// JobId opcional: con un ID fijo un reintento de la misma carga choca con
	// el job anterior en lugar de duplicarla. Vacío deja que BigQuery lo genere.
	JobId string
	// Labels que se adjuntan al job.
	Labels map[string]string
	// Location del job; vacío la resuelve BigQuery por la del dataset.
	Location string
}

// gcsLoaderConfig arma la configuración del driver para la carga.
type gcsLoaderConfig struct {
	source            *bq.GCSReference
	writeDisposition  bq.TableWriteDisposition
	timePartitioning  *bq.TimePartitioning
	clustering        *bq.Clustering
	createDisposition bq.TableCreateDisposition
}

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

// MAX_CLUSTERING_FIELDS es el máximo de columnas de clustering de BigQuery.
const MAX_CLUSTERING_FIELDS = 4

const (
	// SOURCE_FORMAT_JSON es JSON delimitado por líneas (NDJSON): un objeto por
	// línea, con las claves igual a las columnas sin distinguir mayúsculas.
	SOURCE_FORMAT_JSON    SourceFormat = "NEWLINE_DELIMITED_JSON"
	SOURCE_FORMAT_AVRO    SourceFormat = "AVRO"
	SOURCE_FORMAT_PARQUET SourceFormat = "PARQUET"
)

const (
	// WRITE_APPEND agrega las filas a las existentes.
	WRITE_APPEND WriteMode = "APPEND"
	// WRITE_TRUNCATE reemplaza el contenido de la tabla por el del archivo.
	WRITE_TRUNCATE WriteMode = "TRUNCATE"
	// WRITE_EMPTY falla si la tabla ya tiene datos.
	WRITE_EMPTY WriteMode = "EMPTY"
)

const (
	PARTITION_HOUR  PartitionType = "HOUR"
	PARTITION_DAY   PartitionType = "DAY"
	PARTITION_MONTH PartitionType = "MONTH"
	PARTITION_YEAR  PartitionType = "YEAR"
)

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
	if req.DatasetId == "" {
		return "", "", ErrEmptyDatasetID
	}
	if req.TableId == "" {
		return "", "", ErrEmptyTableID
	}

	format := req.Format
	if format == "" {
		format = SOURCE_FORMAT_JSON
	}
	switch format {
	case SOURCE_FORMAT_JSON:
		if len(req.Schema) == 0 {
			return "", "", ErrEmptySchema
		}
	case SOURCE_FORMAT_AVRO, SOURCE_FORMAT_PARQUET:
	default:
		return "", "", fmt.Errorf("%w: %q", ErrInvalidSourceFormat, format)
	}

	mode := req.WriteMode
	if mode == "" {
		mode = WRITE_APPEND
	}
	switch mode {
	case WRITE_APPEND, WRITE_TRUNCATE, WRITE_EMPTY:
	default:
		return "", "", fmt.Errorf("%w: %q", ErrInvalidWriteMode, mode)
	}

	if req.Partitioning != nil {
		switch req.Partitioning.Type {
		case PARTITION_HOUR, PARTITION_DAY, PARTITION_MONTH, PARTITION_YEAR:
		default:
			return "", "", fmt.Errorf("%w: %q", ErrInvalidPartitioning, req.Partitioning.Type)
		}
	}
	if len(req.ClusteringFields) > MAX_CLUSTERING_FIELDS {
		return "", "", ErrTooManyClusteringFields
	}

	return format, mode, nil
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
	case SOURCE_FORMAT_AVRO:
		return bq.Avro
	case SOURCE_FORMAT_PARQUET:
		return bq.Parquet
	default:
		return bq.JSON
	}
}

func toDriverWriteDisposition(mode WriteMode) bq.TableWriteDisposition {
	switch mode {
	case WRITE_TRUNCATE:
		return bq.WriteTruncate
	case WRITE_EMPTY:
		return bq.WriteEmpty
	default:
		return bq.WriteAppend
	}
}
