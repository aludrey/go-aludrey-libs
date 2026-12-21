package firestorerepository

import (
	"context"
	"reflect"
	"testing"
	"time"

	"cloud.google.com/go/firestore"
	pb "cloud.google.com/go/firestore/apiv1/firestorepb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/aludrey/go-aludrey-libs/pkg/repository"
)

type product struct {
	Id   string            `dynamodbav:"id" firestore:"id"`
	Name string            `dynamodbav:"name" firestore:"name"`
	Tags map[string]string `dynamodbav:"tags" firestore:"tags,omitempty"`
}

type stockEntry struct {
	Warehouse string `firestore:"warehouse"`
	Sku       string `firestore:"sku"`
	Units     int    `firestore:"units"`
}

const products = "products"

func newProducts(t *testing.T) (*fakeFirestore, *FirestoreRepository[product]) {
	fake, client := newFakeFirestore(t)
	return fake, newFirestoreRepository[product](client, products, []string{"id"})
}

func storedProduct(id string, name string) map[string]*pb.Value {
	return map[string]*pb.Value{"id": stringValue(id), "name": stringValue(name)}
}

func TestNewFirestoreRepositoryValidatesTheConfig(t *testing.T) {
	ctx := context.Background()
	valid := Config{ProjectId: testProject, CredentialsJSON: `{"type":"service_account"}`}

	_, err := NewFirestoreRepository[product](ctx, valid, "", []string{"id"})
	assert.ErrorIs(t, err, ErrEmptyCollection)

	_, err = NewFirestoreRepository[product](ctx, valid, products, nil)
	assert.ErrorIs(t, err, ErrEmptyKeys)

	_, err = NewFirestoreRepository[product](ctx, Config{CredentialsJSON: valid.CredentialsJSON}, products, []string{"id"})
	assert.ErrorIs(t, err, ErrEmptyProjectId)

	_, err = NewFirestoreRepository[product](ctx, Config{ProjectId: testProject}, products, []string{"id"})
	assert.ErrorIs(t, err, ErrEmptyCredentials)
}

func TestNewFirestoreRepositoryRejectsInvalidCredentials(t *testing.T) {
	_, err := NewFirestoreRepository[product](context.Background(), Config{ProjectId: testProject, CredentialsJSON: "not json"}, products, []string{"id"})

	assert.ErrorContains(t, err, "firestore: creating client")
}

func TestNewFirestoreRepositoryReusesTheClient(t *testing.T) {
	t.Setenv("FIRESTORE_EMULATOR_HOST", "localhost:8681")
	config := Config{ProjectId: testProject, DatabaseId: "reuse-db", CredentialsJSON: `{"type":"service_account"}`}

	first, err := NewFirestoreRepository[product](context.Background(), config, products, []string{"id"})
	require.NoError(t, err)
	second, err := NewFirestoreRepository[stockEntry](context.Background(), config, "stock", []string{"warehouse", "sku"})
	require.NoError(t, err)

	assert.Same(t, first.(*FirestoreRepository[product]).client, second.(*FirestoreRepository[stockEntry]).client)
}

func TestFindAllAppliesInFiltersAndSkipsDeleted(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))
	fake.put(products, "2", storedProduct("2", "Sprite"))
	fake.put(products, "3", storedProduct("3", "Coca"))
	deleted := storedProduct("4", "Fanta")
	deleted[deletedAt] = stringValue("2026-01-01T00:00:00Z")
	fake.put(products, "4", deleted)
	notDeleted := storedProduct("5", "Fanta")
	notDeleted[deletedAt] = nullValue()
	fake.put(products, "5", notDeleted)

	result, err := repo.FindAll(map[string][]string{"name": {"Fanta", "Sprite"}})

	require.NoError(t, err)
	assert.ElementsMatch(t, []product{{Id: "1", Name: "Fanta"}, {Id: "2", Name: "Sprite"}, {Id: "5", Name: "Fanta"}}, result)
	fieldFilter := fake.query.Where.GetFieldFilter()
	assert.Equal(t, "name", fieldFilter.Field.FieldPath)
	assert.Equal(t, pb.StructuredQuery_FieldFilter_IN, fieldFilter.Op)
	assert.Len(t, fieldFilter.Value.GetArrayValue().Values, 2)
}

func TestFindAllCombinesFiltersWithAnd(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))
	fake.put(products, "2", storedProduct("2", "Fanta"))

	result, err := repo.FindAll(map[string][]string{"name": {"Fanta"}, "id": {"2", "3"}})

	require.NoError(t, err)
	assert.Equal(t, []product{{Id: "2", Name: "Fanta"}}, result)
	assert.Len(t, fake.query.Where.GetCompositeFilter().Filters, 2)
}

func TestFindAllWithoutFiltersReturnsTheWholeCollection(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))
	fake.put("other", "2", storedProduct("2", "Sprite"))

	result, err := repo.FindAll(nil)

	require.NoError(t, err)
	assert.Equal(t, []product{{Id: "1", Name: "Fanta"}}, result)
}

func TestFindAllWithoutMatchesReturnsAnEmptySlice(t *testing.T) {
	_, repo := newProducts(t)

	result, err := repo.FindAll(map[string][]string{"name": {"Fanta"}})

	require.NoError(t, err)
	assert.NotNil(t, result)
	assert.Empty(t, result)
}

func TestFindAllRejectsAFilterWithoutValues(t *testing.T) {
	_, repo := newProducts(t)

	_, err := repo.FindAll(map[string][]string{"name": {}})

	assert.ErrorContains(t, err, "filter name has no values")
}

func TestFindAllWrapsTheQueryError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.err = status.Error(codes.PermissionDenied, "denied")

	_, err := repo.FindAll(nil)

	assert.ErrorContains(t, err, "firestore: querying collection products")
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestFindAllWrapsTheDecodeError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", map[string]*pb.Value{"name": {ValueType: &pb.Value_IntegerValue{IntegerValue: 7}}})

	_, err := repo.FindAll(nil)

	assert.ErrorContains(t, err, "firestore: decoding document 1")
}

func TestFindByIdReturnsTheDocument(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))

	result, err := repo.FindById(map[string]string{"id": "1"})

	require.NoError(t, err)
	assert.Equal(t, &product{Id: "1", Name: "Fanta"}, result)
}

func TestFindByIdBuildsTheIdWithTheKeysInOrder(t *testing.T) {
	fake, client := newFakeFirestore(t)
	repo := newFirestoreRepository[stockEntry](client, "stock", []string{"warehouse", "sku"})
	fake.put("stock", "north#A-1", map[string]*pb.Value{
		"warehouse": stringValue("north"),
		"sku":       stringValue("A-1"),
		"units":     {ValueType: &pb.Value_IntegerValue{IntegerValue: 4}},
	})

	result, err := repo.FindById(map[string]string{"sku": "A-1", "warehouse": "north"})

	require.NoError(t, err)
	assert.Equal(t, &stockEntry{Warehouse: "north", Sku: "A-1", Units: 4}, result)
}

func TestFindByIdNotFound(t *testing.T) {
	_, repo := newProducts(t)

	_, err := repo.FindById(map[string]string{"id": "missing"})

	assert.ErrorIs(t, err, repository.ErrItemNotFound)
	assert.EqualError(t, err, "item not found")
}

func TestFindByIdSoftDeletedIsNotFound(t *testing.T) {
	fake, repo := newProducts(t)
	deleted := storedProduct("1", "Fanta")
	deleted[deletedAt] = stringValue("2026-01-01T00:00:00Z")
	fake.put(products, "1", deleted)

	_, err := repo.FindById(map[string]string{"id": "1"})

	assert.ErrorIs(t, err, repository.ErrItemNotFound)
}

func TestFindByIdRejectsInvalidIds(t *testing.T) {
	_, repo := newProducts(t)

	_, err := repo.FindById(map[string]string{"other": "1"})
	assert.ErrorContains(t, err, "firestore: missing key id")

	_, err = repo.FindById(map[string]string{"id": ""})
	assert.ErrorContains(t, err, "firestore: missing key id")

	_, err = repo.FindById(map[string]string{"id": "a/b"})
	assert.ErrorContains(t, err, "cannot contain '/'")
}

func TestFindByIdWrapsTheGetError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.err = status.Error(codes.PermissionDenied, "denied")

	_, err := repo.FindById(map[string]string{"id": "1"})

	assert.ErrorContains(t, err, "firestore: getting document 1")
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestFindByIdWrapsTheDecodeError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", map[string]*pb.Value{"name": {ValueType: &pb.Value_IntegerValue{IntegerValue: 7}}})

	_, err := repo.FindById(map[string]string{"id": "1"})

	assert.ErrorContains(t, err, "firestore: decoding document 1")
}

func TestCreateSetsTheDocumentWithTimestamps(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", map[string]*pb.Value{"old": stringValue("field")})

	result, err := repo.Create(product{Id: "1", Name: "Fanta"})

	require.NoError(t, err)
	assert.Equal(t, &product{Id: "1", Name: "Fanta"}, result)
	stored := fake.stored(products, "1")
	assert.Equal(t, "Fanta", stored.Fields["name"].GetStringValue())
	assert.NotContains(t, stored.Fields, "old")
	assert.NotContains(t, stored.Fields, "tags")
	createdAtValue := stored.Fields[createdAt].GetStringValue()
	_, err = time.Parse(time.RFC3339, createdAtValue)
	assert.NoError(t, err)
	assert.Equal(t, createdAtValue, stored.Fields[updatedAt].GetStringValue())
	assert.Nil(t, fake.lastCommit().Writes[0].UpdateMask)
}

func TestCreateWithACompositeKey(t *testing.T) {
	fake, client := newFakeFirestore(t)
	repo := newFirestoreRepository[stockEntry](client, "stock", []string{"warehouse", "sku"})

	_, err := repo.Create(stockEntry{Warehouse: "north", Sku: "A-1", Units: 4})

	require.NoError(t, err)
	assert.NotNil(t, fake.stored("stock", "north#A-1"))
}

func TestCreateRejectsInvalidKeys(t *testing.T) {
	_, client := newFakeFirestore(t)
	missing := newFirestoreRepository[product](client, products, []string{"sku"})
	_, err := missing.Create(product{Id: "1"})
	assert.ErrorContains(t, err, "firestore: missing key sku")

	type measured struct {
		Weight float64 `firestore:"weight"`
	}
	float := newFirestoreRepository[measured](client, "measures", []string{"weight"})
	_, err = float.Create(measured{Weight: 1.5})
	assert.ErrorContains(t, err, "key weight must be a string or an integer, got float64")
}

func TestNumericKeysAreWrittenAndFoundAsText(t *testing.T) {
	type code string
	type scorecard struct {
		Ids        int64  `firestore:"ids"`
		RangeStart uint16 `firestore:"range_start"`
		Region     code   `firestore:"region"`
		Score      int    `firestore:"score"`
	}
	fake, client := newFakeFirestore(t)
	repo := newFirestoreRepository[scorecard](client, "scorecards", []string{"ids", "range_start", "region"})
	entity := scorecard{Ids: -7, RangeStart: 100, Region: "eu", Score: 640}

	_, err := repo.Create(entity)
	require.NoError(t, err)
	stored := fake.stored("scorecards", "-7#100#eu")
	require.NotNil(t, stored)
	assert.Equal(t, int64(100), stored.Fields["range_start"].GetIntegerValue())

	found, err := repo.FindById(map[string]string{"ids": "-7", "range_start": "100", "region": "eu"})
	require.NoError(t, err)
	assert.Equal(t, &entity, found)

	_, err = repo.Update(scorecard{Ids: -7, RangeStart: 100, Region: "eu", Score: 700})
	require.NoError(t, err)
	assert.Equal(t, int64(700), fake.stored("scorecards", "-7#100#eu").Fields["score"].GetIntegerValue())
}

func TestCreateWrapsTheCommitError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.err = status.Error(codes.PermissionDenied, "denied")

	_, err := repo.Create(product{Id: "1", Name: "Fanta"})

	assert.ErrorContains(t, err, "firestore: creating document 1")
}

func TestUpdateMergesTheEntityKeepingCreatedAt(t *testing.T) {
	fake, repo := newProducts(t)
	existing := storedProduct("1", "Fanta")
	existing[createdAt] = stringValue("2025-01-01T00:00:00Z")
	existing["stock"] = stringValue("kept")
	existing["tags"] = &pb.Value{ValueType: &pb.Value_MapValue{MapValue: &pb.MapValue{Fields: map[string]*pb.Value{"old": stringValue("x")}}}}
	fake.put(products, "1", existing)

	result, err := repo.Update(product{Id: "1", Name: "Sprite", Tags: map[string]string{"new": "y"}})

	require.NoError(t, err)
	assert.Equal(t, "Sprite", result.Name)
	stored := fake.stored(products, "1")
	assert.Equal(t, "Sprite", stored.Fields["name"].GetStringValue())
	assert.Equal(t, "2025-01-01T00:00:00Z", stored.Fields[createdAt].GetStringValue())
	assert.Equal(t, "kept", stored.Fields["stock"].GetStringValue())
	assert.NotEmpty(t, stored.Fields[updatedAt].GetStringValue())
	tags := stored.Fields["tags"].GetMapValue().Fields
	assert.Contains(t, tags, "new")
	assert.NotContains(t, tags, "old")
	assert.ElementsMatch(t, []string{"id", "name", "tags", updatedAt}, fake.lastCommit().Writes[0].UpdateMask.FieldPaths)
}

func TestUpdateCreatesTheDocumentIfMissing(t *testing.T) {
	fake, repo := newProducts(t)

	_, err := repo.Update(product{Id: "1", Name: "Fanta"})

	require.NoError(t, err)
	assert.Equal(t, "1", fake.stored(products, "1").Fields["id"].GetStringValue())
}

func TestUpdateNeverOverwritesTheAuditFields(t *testing.T) {
	type audited struct {
		Id        string `firestore:"id"`
		CreatedAt string `firestore:"created_at"`
		DeletedAt string `firestore:"deleted_at"`
	}
	fake, client := newFakeFirestore(t)
	repo := newFirestoreRepository[audited](client, products, []string{"id"})

	_, err := repo.Update(audited{Id: "1", CreatedAt: "x", DeletedAt: "y"})

	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"id", updatedAt}, fake.lastCommit().Writes[0].UpdateMask.FieldPaths)
}

func TestUpdateRejectsAMissingKey(t *testing.T) {
	_, client := newFakeFirestore(t)
	repo := newFirestoreRepository[product](client, products, []string{"sku"})

	_, err := repo.Update(product{Id: "1"})

	assert.ErrorContains(t, err, "firestore: missing key sku")
}

func TestUpdateWrapsTheCommitError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.err = status.Error(codes.PermissionDenied, "denied")

	_, err := repo.Update(product{Id: "1", Name: "Fanta"})

	assert.ErrorContains(t, err, "firestore: updating document 1")
}

func TestDeleteRemovesTheDocument(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))

	require.NoError(t, repo.Delete(map[string]string{"id": "1"}))
	assert.Nil(t, fake.stored(products, "1"))

	assert.NoError(t, repo.Delete(map[string]string{"id": "1"}))
}

func TestDeleteRejectsAMissingKey(t *testing.T) {
	_, repo := newProducts(t)

	assert.ErrorContains(t, repo.Delete(map[string]string{}), "firestore: missing key id")
}

func TestDeleteWrapsTheCommitError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.err = status.Error(codes.PermissionDenied, "denied")

	assert.ErrorContains(t, repo.Delete(map[string]string{"id": "1"}), "firestore: deleting document 1")
}

func TestSoftDeleteMarksTheDocument(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))

	require.NoError(t, repo.SoftDelete(map[string]string{"id": "1"}))

	stored := fake.stored(products, "1")
	assert.Equal(t, "Fanta", stored.Fields["name"].GetStringValue())
	assert.NotEmpty(t, stored.Fields[deletedAt].GetStringValue())
	assert.True(t, fake.lastCommit().Writes[0].CurrentDocument.GetExists())
	_, err := repo.FindById(map[string]string{"id": "1"})
	assert.ErrorIs(t, err, repository.ErrItemNotFound)
	assert.ErrorIs(t, repo.SoftDelete(map[string]string{"id": "1"}), repository.ErrItemNotFound)
}

func TestSoftDeleteNotFound(t *testing.T) {
	_, repo := newProducts(t)

	assert.ErrorIs(t, repo.SoftDelete(map[string]string{"id": "1"}), repository.ErrItemNotFound)
}

func TestSoftDeleteWrapsTheCommitError(t *testing.T) {
	fake, repo := newProducts(t)
	fake.put(products, "1", storedProduct("1", "Fanta"))
	fake.commitErr = status.Error(codes.PermissionDenied, "denied")

	err := repo.SoftDelete(map[string]string{"id": "1"})

	assert.ErrorContains(t, err, "firestore: soft deleting document 1")
	assert.Equal(t, codes.PermissionDenied, status.Code(err))
}

func TestEntityFieldsFollowsTheFirestoreTags(t *testing.T) {
	type base struct {
		Owner string `firestore:"owner"`
		Name  string `firestore:"base_name"`
	}
	type entity struct {
		base
		Id        string    `firestore:"id"`
		Name      string    `firestore:"base_name"`
		Ignored   string    `firestore:"-"`
		Empty     string    `firestore:"empty,omitempty"`
		Zero      time.Time `firestore:"zero,omitzero"`
		Stamp     time.Time `firestore:"stamp,serverTimestamp"`
		Untagged  int
		unexposed string
	}

	fields, err := entityFields(&entity{base: base{Owner: "ana", Name: "inner"}, Id: "1", Name: "outer", Ignored: "x", Untagged: 3, unexposed: "y"})

	require.NoError(t, err)
	assert.Equal(t, map[string]interface{}{
		"owner":     "ana",
		"base_name": "outer",
		"id":        "1",
		"stamp":     firestore.ServerTimestamp,
		"Untagged":  3,
	}, fields)
}

func TestEntityFieldsRejectsNonStructs(t *testing.T) {
	_, err := entityFields("text")
	assert.ErrorContains(t, err, "entity must be a struct")

	var nilProduct *product
	_, err = entityFields(nilProduct)
	assert.ErrorContains(t, err, "entity is nil")
}

func TestIsEmptyValue(t *testing.T) {
	var nilPointer *product
	var nilInterface interface{}
	empty := []interface{}{"", false, 0, uint(0), 0.0, nilPointer, []string{}, map[string]string{}, time.Time{}}
	for _, value := range empty {
		assert.True(t, isEmptyValue(reflect.ValueOf(value)), "%T should be empty", value)
	}
	assert.True(t, isEmptyValue(reflect.ValueOf(&nilInterface).Elem()))
	notEmpty := []interface{}{"a", true, 1, uint(1), 0.5, &product{}, []string{"a"}, time.Now(), struct{}{}}
	for _, value := range notEmpty {
		assert.False(t, isEmptyValue(reflect.ValueOf(value)), "%T should not be empty", value)
	}
}
