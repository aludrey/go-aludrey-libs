package kms

import (
	"errors"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/kms"
)

func DecryptWithKMSkey(kmsId string, awsRegion string, encryptedData []byte) ([]byte, error) {

	// Create KMS service client
	kmsService := createKMSClient(awsRegion)

	// Decrypt the data
	result, err := kmsService.Decrypt(&kms.DecryptInput{
		CiphertextBlob: encryptedData,
		KeyId:          aws.String(kmsId),
	})

	if err != nil {
		err = errors.New("Got error decrypting data: " + err.Error())
		return nil, err
	}

	return result.Plaintext, err
}

func EncryptWithKMSkey(kmsId string, awsRegion string, decryptedData []byte) ([]byte, error) {

	// Create KMS service client
	kmsService := createKMSClient(awsRegion)

	// Encrypt the data
	result, err := kmsService.Encrypt(&kms.EncryptInput{
		KeyId:     aws.String(kmsId),
		Plaintext: decryptedData,
	})

	if err != nil {
		err = errors.New("Got error encrypting data: " + err.Error())
		return nil, err
	}

	return result.CiphertextBlob, nil
}

func createKMSClient(region string) *kms.KMS {
	// Create AWS Session
	sess := session.Must(session.NewSessionWithOptions(session.Options{
		SharedConfigState: session.SharedConfigEnable,
	}))

	// Return KMS client
	return kms.New(sess)
}
