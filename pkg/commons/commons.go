package commons

import (
	"errors"
	"log"
	"os"

	"github.com/aludrey/go-aludrey-libs/pkg/entity"
	"github.com/google/uuid"
)

var config *entity.Config

func GenerateId() string {
	uuidString := uuid.New()
	uuid := uuidString.String()
	return uuid
}

func GetConfig() *entity.Config {
	conf, err := getConfig()
	if err != nil {
		log.Fatal(err)
		return nil
	}
	return conf
}

func LoadEnvironment() (string, error) {
	environment, present := os.LookupEnv("ENV")
	if present && environment != "" {
		return environment, nil
	}
	err := errors.New("variable de ambiente ENV no puede ser nula")
	return "", err

}

func getConfig() (*entity.Config, error) {

	if config != nil {
		return config, nil
	}

	return loadConfig()
}

func loadConfig() (*entity.Config, error) {
	config = &entity.Config{}

	// Set default Value
	config.AwsRegion = "us-east-2"
	config.BucketTest = "aludrey-dev-bucket-test"
	config.QueueTest = "aludrey-dev-sqs-test"

	// Get values from environment variables
	awsRegion, awsRegionPresent := os.LookupEnv("AWS_REGION")
	bucketTestName, bucketTestNamePresent := os.LookupEnv("BUCKET_TEST_NAME")
	queueTestName, queueTestNamePresent := os.LookupEnv("QUEUE_TEST_NAME")

	if awsRegionPresent {
		config.AwsRegion = awsRegion
	}
	if bucketTestNamePresent {
		config.BucketTest = bucketTestName
	}
	if queueTestNamePresent {
		config.QueueTest = queueTestName
	}

	return config, nil
}
