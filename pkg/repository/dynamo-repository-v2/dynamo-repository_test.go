package dynamorepository

import (
	"errors"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/service/dynamodb"
	"github.com/aws/aws-sdk-go/service/dynamodb/dynamodbiface"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type product struct {
	Id   string `dynamodbav:"id"`
	Name string `dynamodbav:"name"`
}

// recordingDynamo answers the plain (non context) calls of the repository
// and keeps the last input of each.
type recordingDynamo struct {
	dynamodbiface.DynamoDBAPI
	scan   *dynamodb.ScanInput
	get    *dynamodb.GetItemInput
	put    *dynamodb.PutItemInput
	update *dynamodb.UpdateItemInput
	delete *dynamodb.DeleteItemInput
	items  []map[string]*dynamodb.AttributeValue
	item   map[string]*dynamodb.AttributeValue
	err    error
	putErr error
}

func (f *recordingDynamo) Scan(in *dynamodb.ScanInput) (*dynamodb.ScanOutput, error) {
	f.scan = in
	return &dynamodb.ScanOutput{Items: f.items}, f.err
}

func (f *recordingDynamo) GetItem(in *dynamodb.GetItemInput) (*dynamodb.GetItemOutput, error) {
	f.get = in
	return &dynamodb.GetItemOutput{Item: f.item}, f.err
}

func (f *recordingDynamo) PutItem(in *dynamodb.PutItemInput) (*dynamodb.PutItemOutput, error) {
	f.put = in

	return &dynamodb.PutItemOutput{}, f.putErr
}

func (f *recordingDynamo) UpdateItem(in *dynamodb.UpdateItemInput) (*dynamodb.UpdateItemOutput, error) {
	f.update = in
	return &dynamodb.UpdateItemOutput{}, f.err
}

func (f *recordingDynamo) DeleteItem(in *dynamodb.DeleteItemInput) (*dynamodb.DeleteItemOutput, error) {
	f.delete = in
	return &dynamodb.DeleteItemOutput{}, f.err
}

func storedProduct(id string, name string) map[string]*dynamodb.AttributeValue {
	return map[string]*dynamodb.AttributeValue{
		"id":   {S: aws.String(id)},
		"name": {S: aws.String(name)},
	}
}

func newProducts(db *recordingDynamo) *DynamoRepository[product] {
	return newDynamoRepository[product](db, "products", []string{"id"})
}

func TestNewDynamoRepositoryUsesTheRegionClient(t *testing.T) {
	first := NewDynamoRepository[product]("us-east-2", "products", []string{"id"}).(*DynamoRepository[product])
	second := NewDynamoConditionalRepository[product]("us-east-2", "products", []string{"id"}).(*DynamoRepository[product])

	assert.Same(t, first.db, second.db)
	assert.Equal(t, "products", aws.StringValue(first.tableName))
}

func TestFindAllBuildsTheFilterAndSkipsDeleted(t *testing.T) {
	db := &recordingDynamo{items: []map[string]*dynamodb.AttributeValue{storedProduct("1", "Fanta")}}

	result, err := newProducts(db).FindAll(map[string][]string{"name": {"Fanta", "Sprite"}})

	require.NoError(t, err)
	assert.Equal(t, []product{{Id: "1", Name: "Fanta"}}, result)
	assert.Equal(t, "(#name_0 = :name_0 OR #name_1 = :name_1) AND (attribute_not_exists(#deleted_at) or #deleted_at = :null)", aws.StringValue(db.scan.FilterExpression))
	assert.Equal(t, "Sprite", aws.StringValue(db.scan.ExpressionAttributeValues[":name_1"].S))
	assert.Equal(t, "name", aws.StringValue(db.scan.ExpressionAttributeNames["#name_0"]))
}

func TestFindAllErrors(t *testing.T) {
	_, err := newProducts(&recordingDynamo{err: errors.New("boom")}).FindAll(nil)
	assert.Error(t, err)

	bad := map[string]*dynamodb.AttributeValue{"id": {L: []*dynamodb.AttributeValue{}}}
	_, err = newProducts(&recordingDynamo{items: []map[string]*dynamodb.AttributeValue{bad}}).FindAll(nil)
	assert.Error(t, err)
}

func TestFindById(t *testing.T) {
	db := &recordingDynamo{item: storedProduct("1", "Fanta")}

	result, err := newProducts(db).FindById(map[string]string{"id": "1", "other": "ignored"})

	require.NoError(t, err)
	assert.Equal(t, &product{Id: "1", Name: "Fanta"}, result)
	assert.Equal(t, map[string]*dynamodb.AttributeValue{"id": {S: aws.String("1")}}, db.get.Key)
}

func TestFindByIdNotFound(t *testing.T) {
	deleted := storedProduct("1", "Fanta")
	deleted["deleted_at"] = &dynamodb.AttributeValue{S: aws.String("2026-12-08T10:00:00Z")}

	for _, db := range []*recordingDynamo{{}, {item: deleted}, {err: errors.New("boom")}} {
		_, err := newProducts(db).FindById(map[string]string{"id": "1"})
		assert.Error(t, err)
	}
}

func TestCreateAddsTheTimestamps(t *testing.T) {
	db := &recordingDynamo{}

	result, err := newProducts(db).Create(product{Id: "1", Name: "Fanta"})

	require.NoError(t, err)
	assert.Equal(t, "Fanta", result.Name)
	assert.NotNil(t, db.put.Item["created_at"].S)
	assert.NotNil(t, db.put.Item["updated_at"].S)
	assert.Equal(t, "products", aws.StringValue(db.put.TableName))
}

func TestCreateError(t *testing.T) {
	_, err := newProducts(&recordingDynamo{putErr: errors.New("boom")}).Create(product{Id: "1"})

	assert.Error(t, err)
}

func TestUpdateSetsEveryFieldButTheKeys(t *testing.T) {
	db := &recordingDynamo{}

	_, err := newProducts(db).Update(product{Id: "1", Name: "Fanta"})

	require.NoError(t, err)
	assert.Equal(t, map[string]*dynamodb.AttributeValue{"id": {S: aws.String("1")}}, db.update.Key)
	assert.Equal(t, "SET #updated_at = :updated_at, #name = :name", aws.StringValue(db.update.UpdateExpression))
	assert.Equal(t, "Fanta", aws.StringValue(db.update.ExpressionAttributeValues[":name"].S))
}

func TestUpdateErrors(t *testing.T) {
	_, err := newDynamoRepository[product](&recordingDynamo{}, "products", []string{"missing"}).Update(product{Id: "1"})
	assert.ErrorContains(t, err, "missing key missing")

	_, err = newProducts(&recordingDynamo{err: errors.New("boom")}).Update(product{Id: "1"})
	assert.Error(t, err)
}

func TestDelete(t *testing.T) {
	db := &recordingDynamo{}

	err := newProducts(db).Delete(map[string]string{"id": "1"})

	require.NoError(t, err)
	assert.Equal(t, "1", aws.StringValue(db.delete.Key["id"].S))
}

func TestSoftDeleteMarksTheItem(t *testing.T) {
	db := &recordingDynamo{item: storedProduct("1", "Fanta")}

	err := newProducts(db).SoftDelete(map[string]string{"id": "1"})

	require.NoError(t, err)
	assert.NotNil(t, db.put.Item["deleted_at"].S)
	assert.Equal(t, "Fanta", aws.StringValue(db.put.Item["name"].S))
}

func TestSoftDeleteErrors(t *testing.T) {
	err := newProducts(&recordingDynamo{}).SoftDelete(map[string]string{"id": "1"})
	assert.Error(t, err)

	err = newProducts(&recordingDynamo{item: storedProduct("1", "Fanta"), putErr: errors.New("boom")}).SoftDelete(map[string]string{"id": "1"})
	assert.Error(t, err)
}
