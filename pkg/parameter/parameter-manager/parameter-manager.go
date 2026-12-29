// Package parametermanager carga los parámetros de una app desde Parameter
// Manager, el equivalente en GCP del Parameter Store de AWS.
package parametermanager

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path"
	"sort"
	"strings"
	"time"

	gcpparametermanager "cloud.google.com/go/parametermanager/apiv1"
	"cloud.google.com/go/parametermanager/apiv1/parametermanagerpb"
	"golang.org/x/sync/errgroup"
	"google.golang.org/api/iterator"
	"google.golang.org/api/option"
)

// ParameterManagerProvider lee los parámetros regionales <env>-<app>-<param>
// de un proyecto.
type ParameterManagerProvider struct {
	projectId string
	region    string
	envOnly   bool // no lee nada: valen las variables ya definidas
	connect   func(ctx context.Context, region string) (parameterApi, error)
}

type googleClient struct {
	client *gcpparametermanager.Client
}

const (
	// loadTimeout limita la carga completa, para que un problema de red termine
	// en un error claro y no en un startup probe fallido.
	loadTimeout = 10 * time.Second

	// maxReads limita cuántos parámetros se leen a la vez.
	maxReads = 10

	appLabel = "app"
)

// parameterApi es la parte de Parameter Manager que se usa, con todas las
// páginas ya leídas.
type parameterApi interface {
	listParameters(ctx context.Context, parent string) ([]*parametermanagerpb.Parameter, error)
	listVersions(ctx context.Context, parameter string) ([]*parametermanagerpb.ParameterVersion, error)
	render(ctx context.Context, version string) ([]byte, error)
	close() error
}

// NewParameterManagerProvider crea el provider de los parámetros de projectId
// en region.
func NewParameterManagerProvider(projectId string, region string) (*ParameterManagerProvider, error) {
	if projectId == "" {
		return nil, errors.New("parametermanager: GOOGLE_CLOUD_PROJECT is empty")
	}
	if region == "" {
		return nil, errors.New("parametermanager: GCP_REGION is empty")
	}
	return &ParameterManagerProvider{projectId: projectId, region: region, connect: connect}, nil
}

// Load define una variable de entorno <PARAM> por cada parámetro
// <environment>-<appName>-<param>. Pisa las variables existentes, igual que la
// carga desde AWS. Si falla alguna lectura, no define ninguna.
func (p *ParameterManagerProvider) Load(ctx context.Context, environment string, appName string) error {
	if p.envOnly {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, loadTimeout)
	defer cancel()

	client, err := p.connect(ctx, p.region)
	if err != nil {
		return fmt.Errorf("parametermanager: create client: %w", err)
	}
	defer func() {
		if err := client.close(); err != nil {
			log.Printf("parametermanager: close client: %v", err)
		}
	}()

	app := strings.ToLower(appName)
	prefix := strings.ToLower(environment) + "-" + app + "-"
	parent := fmt.Sprintf("projects/%s/locations/%s", p.projectId, p.region)
	parameters, err := client.listParameters(ctx, parent)
	if err != nil {
		return fmt.Errorf("parametermanager: list parameters in %s: %w", parent, err)
	}

	var ids, names []string // nombre completo en Parameter Manager y variable de entorno
	for _, parameter := range parameters {
		name, hasPrefix := strings.CutPrefix(path.Base(parameter.GetName()), prefix)
		// Sólo con el prefijo, "dev-api-" también incluiría "dev-api-layouts-".
		if !hasPrefix || name == "" || parameter.GetLabels()[appLabel] != app {
			continue
		}
		ids = append(ids, parameter.GetName())
		names = append(names, strings.ToUpper(name))
	}
	if len(ids) == 0 {
		log.Printf("parametermanager: no parameters %s* with label app=%s in %s", prefix, app, parent)
		return nil
	}

	values := make([]string, len(ids))
	group, groupCtx := errgroup.WithContext(ctx)
	group.SetLimit(maxReads)
	for i, id := range ids {
		group.Go(func() (err error) {
			values[i], err = readNewest(groupCtx, client, id)
			return err
		})
	}
	if err := group.Wait(); err != nil {
		return err
	}

	for i, name := range names {
		if err := os.Setenv(name, values[i]); err != nil {
			return fmt.Errorf("parametermanager: set %s: %w", name, err)
		}
	}
	// Sólo los nombres, nunca los valores.
	sort.Strings(names)
	log.Printf("parametermanager: %d loaded from %s with prefix %s: %s", len(names), parent, prefix, strings.Join(names, ", "))
	return nil
}

// readNewest lee la versión habilitada más nueva. Puede haber dos por un
// momento, mientras Terraform reemplaza un valor.
func readNewest(ctx context.Context, client parameterApi, parameter string) (string, error) {
	versions, err := client.listVersions(ctx, parameter)
	if err != nil {
		return "", fmt.Errorf("parametermanager: list versions of %s: %w", parameter, err)
	}
	var newest *parametermanagerpb.ParameterVersion
	for _, version := range versions {
		if version.GetDisabled() {
			continue
		}
		if newest == nil || version.GetCreateTime().AsTime().After(newest.GetCreateTime().AsTime()) {
			newest = version
		}
	}
	if newest == nil {
		return "", fmt.Errorf("parametermanager: %s has no enabled version", parameter)
	}
	value, err := client.render(ctx, newest.GetName())
	if err != nil {
		return "", fmt.Errorf("parametermanager: render %s: %w", newest.GetName(), err)
	}
	return string(value), nil
}

// connect usa el endpoint regional, obligatorio para los parámetros
// regionales, y la cuenta del propio servicio.
func connect(ctx context.Context, region string) (parameterApi, error) {
	endpoint := fmt.Sprintf("parametermanager.%s.rep.googleapis.com:443", region)
	client, err := gcpparametermanager.NewClient(ctx, option.WithEndpoint(endpoint))
	if err != nil {
		return nil, err
	}
	return googleClient{client: client}, nil
}

func (g googleClient) listParameters(ctx context.Context, parent string) ([]*parametermanagerpb.Parameter, error) {
	return collect(g.client.ListParameters(ctx, &parametermanagerpb.ListParametersRequest{Parent: parent}).Next)
}

func (g googleClient) listVersions(ctx context.Context, parameter string) ([]*parametermanagerpb.ParameterVersion, error) {
	return collect(g.client.ListParameterVersions(ctx, &parametermanagerpb.ListParameterVersionsRequest{Parent: parameter}).Next)
}

func (g googleClient) render(ctx context.Context, version string) ([]byte, error) {
	response, err := g.client.RenderParameterVersion(ctx, &parametermanagerpb.RenderParameterVersionRequest{Name: version})
	if err != nil {
		return nil, err
	}
	if rendered := response.GetRenderedPayload(); len(rendered) > 0 {
		return rendered, nil
	}
	return response.GetPayload().GetData(), nil
}

func (g googleClient) close() error { return g.client.Close() }

// collect lee todas las páginas de un iterador de Google.
func collect[T any](next func() (T, error)) ([]T, error) {
	var all []T
	for {
		item, err := next()
		if errors.Is(err, iterator.Done) {
			return all, nil
		}
		if err != nil {
			return nil, err
		}
		all = append(all, item)
	}
}
