package parameter

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/aws/aws-sdk-go/aws"
	"github.com/aws/aws-sdk-go/aws/credentials"
	"github.com/aws/aws-sdk-go/aws/session"
	"github.com/aws/aws-sdk-go/service/ssm"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// FAILED_PAGE as a page makes the fake answer that request with an error.
const FAILED_PAGE = ""

// useFakeSSM points the package client at a local server that answers each
// GetParametersByPath with the next page of pages and returns the requests it
// receives.
func useFakeSSM(t *testing.T, pages ...string) *[]map[string]any {
	t.Helper()

	var requests []map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		request := map[string]any{}
		require.NoError(t, json.Unmarshal(body, &request))
		requests = append(requests, request)

		w.Header().Set("Content-Type", "application/x-amz-json-1.1")
		response := pages[len(requests)-1]
		if response == FAILED_PAGE {
			w.WriteHeader(http.StatusBadRequest)
			response = `{"__type":"AccessDeniedException","message":"denied"}`
		}
		_, err = w.Write([]byte(response))
		require.NoError(t, err)
	}))
	t.Cleanup(server.Close)

	fakeSess, err := session.NewSession(&aws.Config{
		Region:      aws.String("us-east-2"),
		Endpoint:    aws.String(server.URL),
		Credentials: credentials.NewStaticCredentials("AKIDTEST", "SECRETTEST", ""),
		MaxRetries:  aws.Int(0),
	})
	require.NoError(t, err)
	previousSess, previousClient := sess, client
	sess, client = fakeSess, ssm.New(fakeSess)
	t.Cleanup(func() { sess, client = previousSess, previousClient })

	return &requests
}

func TestLoadParametersSetsEveryPage(t *testing.T) {
	t.Setenv("UNIT_PARAM_ONE", "")
	t.Setenv("UNIT_PARAM_TWO", "")
	requests := useFakeSSM(t,
		`{"Parameters":[{"Name":"/dev/app/unit_param_one","Value":"1"}],"NextToken":"next"}`,
		`{"Parameters":[{"Name":"/dev/app/unit_param_two","Value":"2"}]}`,
	)

	err := LoadParameters("DEV", "App")

	require.NoError(t, err)
	assert.Equal(t, "1", os.Getenv("UNIT_PARAM_ONE"))
	assert.Equal(t, "2", os.Getenv("UNIT_PARAM_TWO"))
	require.Len(t, *requests, 2)
	assert.Equal(t, "/dev/app", (*requests)[0]["Path"])
	assert.Equal(t, true, (*requests)[0]["WithDecryption"])
	assert.Equal(t, "next", (*requests)[1]["NextToken"])
}

func TestLoadParametersWithoutParameters(t *testing.T) {
	requests := useFakeSSM(t, `{"Parameters":[]}`)

	require.NoError(t, LoadParameters("dev", "app"))
	assert.Len(t, *requests, 1)
}

func TestLoadParametersError(t *testing.T) {
	useFakeSSM(t, FAILED_PAGE)

	assert.Error(t, LoadParameters("dev", "app"))
}

func TestLoadParametersErrorOnALaterPage(t *testing.T) {
	t.Setenv("UNIT_PARAM_THREE", "")
	useFakeSSM(t, `{"Parameters":[{"Name":"/dev/app/unit_param_three","Value":"3"}],"NextToken":"next"}`, FAILED_PAGE)

	assert.Error(t, LoadParameters("dev", "app"))
}

func TestGetSSMClientIsBuiltOnce(t *testing.T) {
	previousSess, previousClient := sess, client
	sess, client = nil, nil
	t.Cleanup(func() { sess, client = previousSess, previousClient })

	first, err := getSSMClient()
	require.NoError(t, err)
	second, err := getSSMClient()
	require.NoError(t, err)

	assert.Same(t, first, second)
}
