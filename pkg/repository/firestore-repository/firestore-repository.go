package firestorerepository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"

	"cloud.google.com/go/firestore"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/aludrey/go-aludrey-libs/pkg/repository"
)

// Config trae lo necesario para conectarse a Firestore. DatabaseId vacío usa la base "(default)";
// CredentialsJSON es el JSON del key de una cuenta de servicio (type "service_account").
type Config struct {
	ProjectId       string
	DatabaseId      string
	CredentialsJSON string
}

// FirestoreRepository implementa repository.Repository sobre una colección de Firestore con la misma
// semántica que el repositorio de DynamoDB: el ID de cada documento son los valores de keys, en orden.
type FirestoreRepository[T interface{}] struct {
	client     *firestore.Client
	collection string
	keys       []string
}

const (
	createdAt = "created_at"
	updatedAt = "updated_at"
	deletedAt = "deleted_at"
	// keySeparator une los valores de una clave compuesta en el ID del documento.
	keySeparator = "#"
)

var (
	ErrEmptyProjectId   = errors.New("firestore: project id is required")
	ErrEmptyCredentials = errors.New("firestore: credentials are required")
	ErrEmptyCollection  = errors.New("firestore: collection is required")
	ErrEmptyKeys        = errors.New("firestore: at least one key is required")
)

var (
	clientsMutex sync.Mutex
	clients      = make(map[string]*firestore.Client)
)

// NewFirestoreRepository devuelve el repositorio de la colección. El cliente de Firestore se reutiliza entre
// repositorios del mismo proyecto, base y credenciales.
func NewFirestoreRepository[T interface{}](ctx context.Context, config Config, collection string, keys []string) (repository.Repository[T], error) {
	if strings.TrimSpace(collection) == "" {
		return nil, ErrEmptyCollection
	}
	if len(keys) == 0 {
		return nil, ErrEmptyKeys
	}
	client, err := getClient(ctx, config)
	if err != nil {
		return nil, err
	}
	return newFirestoreRepository[T](client, collection, keys), nil
}

func newFirestoreRepository[T interface{}](client *firestore.Client, collection string, keys []string) *FirestoreRepository[T] {
	return &FirestoreRepository[T]{
		client:     client,
		collection: collection,
		keys:       keys,
	}
}

// FindAll devuelve los documentos no borrados que cumplen todos los filtros; cada filtro acepta cualquiera
// de sus valores (Where campo "in" valores). Recorre la consulta completa, sin cortar por páginas.
func (r *FirestoreRepository[T]) FindAll(filters map[string][]string) ([]T, error) {
	ctx := context.Background()
	query := r.client.Collection(r.collection).Query
	for field, values := range filters {
		if len(values) == 0 {
			return nil, fmt.Errorf("firestore: filter %s has no values", field)
		}
		query = query.Where(field, "in", values)
	}

	result := []T{}
	documents := query.Documents(ctx)
	defer documents.Stop()
	for {
		snapshot, err := documents.Next()
		if errors.Is(err, iterator.Done) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("firestore: querying collection %s: %w", r.collection, err)
		}
		if isDeleted(snapshot) {
			continue
		}
		var item T
		if err := snapshot.DataTo(&item); err != nil {
			return nil, fmt.Errorf("firestore: decoding document %s: %w", snapshot.Ref.ID, err)
		}
		result = append(result, item)
	}
	return result, nil
}

// FindById devuelve repository.ErrItemNotFound si el documento no existe o está borrado de forma lógica.
func (r *FirestoreRepository[T]) FindById(id map[string]string) (*T, error) {
	documentId, err := r.documentId(id)
	if err != nil {
		return nil, err
	}
	snapshot, err := r.client.Collection(r.collection).Doc(documentId).Get(context.Background())
	if status.Code(err) == codes.NotFound {
		return nil, repository.ErrItemNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("firestore: getting document %s: %w", documentId, err)
	}
	if isDeleted(snapshot) {
		return nil, repository.ErrItemNotFound
	}
	var result T
	if err := snapshot.DataTo(&result); err != nil {
		return nil, fmt.Errorf("firestore: decoding document %s: %w", documentId, err)
	}
	return &result, nil
}

// Create escribe la entidad completa (pisando el documento si ya existía) con created_at y updated_at.
func (r *FirestoreRepository[T]) Create(entity T) (*T, error) {
	data, err := entityFields(entity)
	if err != nil {
		return nil, err
	}
	documentId, err := r.entityDocumentId(data)
	if err != nil {
		return nil, err
	}
	now := time.Now().Format(time.RFC3339)
	data[createdAt] = now
	data[updatedAt] = now

	if _, err := r.client.Collection(r.collection).Doc(documentId).Set(context.Background(), data); err != nil {
		return nil, fmt.Errorf("firestore: creating document %s: %w", documentId, err)
	}
	return &entity, nil
}

// Update reemplaza los campos de la entidad y updated_at, sin tocar created_at, deleted_at ni los campos del
// documento que la entidad no tiene. Si el documento no existe, lo crea.
func (r *FirestoreRepository[T]) Update(entity T) (*T, error) {
	data, err := entityFields(entity)
	if err != nil {
		return nil, err
	}
	documentId, err := r.entityDocumentId(data)
	if err != nil {
		return nil, err
	}
	delete(data, createdAt)
	delete(data, deletedAt)
	data[updatedAt] = time.Now().Format(time.RFC3339)

	// Merge por campo de primer nivel: un campo que es un map o un struct se reemplaza entero, como el SET de
	// DynamoDB, en lugar de mezclarse hoja por hoja como haría MergeAll.
	paths := make([]firestore.FieldPath, 0, len(data))
	for field := range data {
		paths = append(paths, firestore.FieldPath{field})
	}
	if _, err := r.client.Collection(r.collection).Doc(documentId).Set(context.Background(), data, firestore.Merge(paths...)); err != nil {
		return nil, fmt.Errorf("firestore: updating document %s: %w", documentId, err)
	}
	return &entity, nil
}

// Delete borra el documento; borrar uno que no existe no es un error.
func (r *FirestoreRepository[T]) Delete(id map[string]string) error {
	documentId, err := r.documentId(id)
	if err != nil {
		return err
	}
	if _, err := r.client.Collection(r.collection).Doc(documentId).Delete(context.Background()); err != nil {
		return fmt.Errorf("firestore: deleting document %s: %w", documentId, err)
	}
	return nil
}

// SoftDelete marca el documento con deleted_at; si no existe o ya está borrado devuelve
// repository.ErrItemNotFound.
func (r *FirestoreRepository[T]) SoftDelete(id map[string]string) error {
	if _, err := r.FindById(id); err != nil {
		return err
	}
	documentId, err := r.documentId(id)
	if err != nil {
		return err
	}
	_, err = r.client.Collection(r.collection).Doc(documentId).Update(context.Background(), []firestore.Update{
		{Path: deletedAt, Value: time.Now().Format(time.RFC3339)},
	})
	if status.Code(err) == codes.NotFound {
		return repository.ErrItemNotFound
	}
	if err != nil {
		return fmt.Errorf("firestore: soft deleting document %s: %w", documentId, err)
	}
	return nil
}

func getClient(ctx context.Context, config Config) (*firestore.Client, error) {
	if strings.TrimSpace(config.ProjectId) == "" {
		return nil, ErrEmptyProjectId
	}
	if strings.TrimSpace(config.CredentialsJSON) == "" {
		return nil, ErrEmptyCredentials
	}
	databaseId := config.DatabaseId
	if databaseId == "" {
		databaseId = firestore.DefaultDatabaseID
	}
	credentialsHash := sha256.Sum256([]byte(config.CredentialsJSON))
	cacheKey := config.ProjectId + "/" + databaseId + "/" + hex.EncodeToString(credentialsHash[:])

	clientsMutex.Lock()
	defer clientsMutex.Unlock()
	if client, ok := clients[cacheKey]; ok {
		return client, nil
	}
	client, err := firestore.NewClientWithDatabase(ctx, config.ProjectId, databaseId, option.WithAuthCredentialsJSON(option.ServiceAccount, []byte(config.CredentialsJSON)))
	if err != nil {
		return nil, fmt.Errorf("firestore: creating client: %w", err)
	}
	clients[cacheKey] = client
	return client, nil
}

// documentId arma el ID del documento con los valores de keys en orden.
func (r *FirestoreRepository[T]) documentId(id map[string]string) (string, error) {
	values := make([]string, 0, len(r.keys))
	for _, key := range r.keys {
		value, ok := id[key]
		if !ok || value == "" {
			return "", fmt.Errorf("firestore: missing key %s", key)
		}
		if strings.Contains(value, "/") {
			return "", fmt.Errorf("firestore: key %s cannot contain '/': %q", key, value)
		}
		values = append(values, value)
	}
	return strings.Join(values, keySeparator), nil
}

// entityDocumentId arma el ID del documento con los campos clave de la entidad, que deben ser texto o enteros.
func (r *FirestoreRepository[T]) entityDocumentId(data map[string]interface{}) (string, error) {
	id := make(map[string]string, len(r.keys))
	for _, key := range r.keys {
		value, ok := data[key]
		if !ok {
			return "", fmt.Errorf("firestore: missing key %s", key)
		}
		text, err := keyText(key, value)
		if err != nil {
			return "", err
		}
		id[key] = text
	}
	return r.documentId(id)
}

// keyText convierte un valor clave en texto. Los enteros se escriben en base 10, que es como llegan en el
// map de FindById; los floats se rechazan porque no tienen una forma de texto estable.
func keyText(key string, value interface{}) (string, error) {
	keyValue := reflect.ValueOf(value)
	switch keyValue.Kind() {
	case reflect.String:
		return keyValue.String(), nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return strconv.FormatInt(keyValue.Int(), 10), nil
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return strconv.FormatUint(keyValue.Uint(), 10), nil
	default:
		return "", fmt.Errorf("firestore: key %s must be a string or an integer, got %T", key, value)
	}
}

func isDeleted(snapshot *firestore.DocumentSnapshot) bool {
	return snapshot.Data()[deletedAt] != nil
}

// entityFields convierte la entidad en un map de sus campos de primer nivel con los nombres de la etiqueta
// firestore, para poder sumarle created_at/updated_at en una sola escritura. Los valores anidados los
// codifica el cliente de Firestore, así que respetan sus propias etiquetas.
func entityFields(entity interface{}) (map[string]interface{}, error) {
	value := reflect.ValueOf(entity)
	for value.Kind() == reflect.Pointer {
		if value.IsNil() {
			return nil, errors.New("firestore: entity is nil")
		}
		value = value.Elem()
	}
	if value.Kind() != reflect.Struct {
		return nil, fmt.Errorf("firestore: entity must be a struct, got %s", value.Kind())
	}
	fields := make(map[string]interface{})
	if err := collectFields(value, fields); err != nil {
		return nil, err
	}
	return fields, nil
}

// collectFields sigue las reglas de etiquetas del cliente de Firestore: "-" omite el campo, omitempty y
// omitzero omiten valores vacíos, serverTimestamp usa la hora del servidor si el valor es cero, y un struct
// embebido sin nombre aporta sus campos al nivel actual (los campos propios tienen prioridad).
func collectFields(value reflect.Value, fields map[string]interface{}) error {
	embedded := make(map[string]interface{})
	valueType := value.Type()
	for i := 0; i < valueType.NumField(); i++ {
		field := valueType.Field(i)
		fieldValue := value.Field(i)
		name, options, skip := parseFirestoreTag(field)
		if skip {
			continue
		}
		if field.Anonymous && name == "" {
			inner := fieldValue
			if inner.Kind() == reflect.Pointer {
				if inner.IsNil() {
					continue
				}
				inner = inner.Elem()
			}
			if inner.Kind() == reflect.Struct {
				if err := collectFields(inner, embedded); err != nil {
					return err
				}
				continue
			}
		}
		if !field.IsExported() {
			continue
		}
		if name == "" {
			name = field.Name
		}
		if (options["omitempty"] && isEmptyValue(fieldValue)) || (options["omitzero"] && fieldValue.IsZero()) {
			continue
		}
		if options["serverTimestamp"] && fieldValue.IsZero() {
			fields[name] = firestore.ServerTimestamp
			continue
		}
		fields[name] = fieldValue.Interface()
	}
	for name, fieldValue := range embedded {
		if _, ok := fields[name]; !ok {
			fields[name] = fieldValue
		}
	}
	return nil
}

func parseFirestoreTag(field reflect.StructField) (string, map[string]bool, bool) {
	tag, ok := field.Tag.Lookup("firestore")
	if !ok {
		return "", nil, false
	}
	if tag == "-" {
		return "", nil, true
	}
	parts := strings.Split(tag, ",")
	options := make(map[string]bool, len(parts)-1)
	for _, option := range parts[1:] {
		options[strings.TrimSpace(option)] = true
	}
	return parts[0], options, false
}

func isEmptyValue(value reflect.Value) bool {
	switch value.Kind() {
	case reflect.Array, reflect.Map, reflect.Slice, reflect.String:
		return value.Len() == 0
	case reflect.Bool:
		return !value.Bool()
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return value.Int() == 0
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return value.Uint() == 0
	case reflect.Float32, reflect.Float64:
		return value.Float() == 0
	case reflect.Interface, reflect.Pointer:
		return value.IsNil()
	case reflect.Struct:
		if t, ok := value.Interface().(time.Time); ok {
			return t.IsZero()
		}
	}
	return false
}
