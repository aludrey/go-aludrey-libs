package parameter

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/aludrey/go-aludrey-libs/pkg/commons"
	"github.com/aludrey/go-aludrey-libs/pkg/entity"
	"github.com/aludrey/go-aludrey-libs/pkg/parameter/factory"
	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ssm"
)

// ssmProvider lee del Parameter Store de AWS (SSM).
type ssmProvider struct{}

var (
	config *entity.Config = commons.GetConfig()
	sess   *session.Session
	client *ssm.SSM
)

// LoadParameters define los parámetros de una app como variables de entorno. Los
// lee del servicio de la nube en la que corre (ver commons.DetectCloud).
func LoadParameters(environment string, appName string) error {
	provider, err := factory.New(commons.DetectCloud(), ssmProvider{})
	if err != nil {
		return err
	}
	return provider.Load(context.Background(), environment, appName)
}

// Load no usa ctx: las llamadas a SSM son las mismas que antes de soportar GCP.
func (ssmProvider) Load(_ context.Context, environment string, appName string) error {
	client, err := getSSMClient()
	if err != nil {
		log.Printf("Error getting ssm client: %v", err)
		return err
	}

	paramsPath := strings.ToLower("/" + environment + "/" + appName)

	params := &ssm.GetParametersByPathInput{
		Path:           aws.String(paramsPath),
		Recursive:      aws.Bool(true),
		WithDecryption: aws.Bool(true),
		MaxResults:     aws.Int64(10),
	}

	result, err := client.GetParametersByPath(params)
	if err != nil {
		fmt.Println("Error getting parameters by path:", err)
		return err
	}
	for result.Parameters != nil && len(result.Parameters) > 0 {
		for _, param := range result.Parameters {
			name := strings.ToUpper(filepath.Base(*param.Name))
			if err := os.Setenv(name, *param.Value); err != nil {
				return fmt.Errorf("setting the environment variable %s: %w", name, err)
			}
		}
		if result.NextToken == nil {
			break
		}
		params.NextToken = result.NextToken
		result, err = client.GetParametersByPath(params)
		if err != nil {
			fmt.Println("Error getting parameters by path:", err)
			return err
		}
	}

	return nil
}

func getSSMClient() (*ssm.SSM, error) {
	if sess == nil {
		paramSess, err := session.NewSession(&aws.Config{
			Region: aws.String(config.AwsRegion),
		})
		if err != nil {
			log.Printf("Error creating session: %v", err)
			return nil, err
		}
		sess = paramSess
	}
	if client == nil {
		client = ssm.New(sess)
	}
	return client, nil
}
