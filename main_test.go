package main

import (
	"os"
	"strings"
	"testing"

	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
	"golang.org/x/mod/modfile"
)

func TestDefaultApplicationWiresSourceProjectProvider(t *testing.T) {
	t.Setenv(config.DefaultProviderBucketEnv.String(), "resources/provider")
	t.Setenv(config.IsProviderLocal.String(), "true")
	t.Setenv(config.DefaultProviderGCPSourceProjectPathEnv.String(), "source-projects.yaml")
	t.Setenv(config.DefaultProviderSinkForProjectPathEnv.String(), "backup-provider.yaml")
	client := &gcs.MockGcsClient{ClientInitialized: true, ShouldFail: true}
	args, err := defaultAppArguments(t.Context(), client, provider.NewDefaultImpersonatedTokenConfigProvider())
	require.NoError(t, err)
	require.NoError(t, args.Validate())
	metadata, err := args.SourceGCPProjectProvider.GetSourceGCPProject(t.Context(), "test-penelope")
	require.NoError(t, err)
	require.Equal(t, provider.A1Irrelevant, metadata.AvailabilityClass)
	dest, err := args.SinkGCPProjectProvider.GetSinkGCPProjectID(t.Context(), "test-penelope")
	require.NoError(t, err)
	require.Equal(t, "test-penelope-backup", dest)
	args.SourceGCPProjectProvider = nil
	require.ErrorContains(t, args.Validate(), "SourceGCPProjectProvider")
	t.Setenv(config.DefaultProviderGCPSourceProjectPathEnv.String(), "")
	_, err = defaultAppArguments(t.Context(), client, provider.NewDefaultImpersonatedTokenConfigProvider())
	require.ErrorContains(t, err, config.DefaultProviderGCPSourceProjectPathEnv.String())
}

func TestAppEngineRuntimeAndFrontendHandler(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	require.NoError(t, err)
	module, err := modfile.ParseLax("go.mod", data, nil)
	require.NoError(t, err)
	parts := strings.Split(module.Go.Version, ".")
	var app struct {
		Runtime  string
		Handlers []struct{ URL, Script, Secure string }
		Env      map[string]string `yaml:"env_variables"`
	}
	data, err = os.ReadFile("app.yaml")
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(data, &app))
	require.Equal(t, "go"+parts[0]+parts[1], app.Runtime)
	require.Equal(t, "frontend/dist", app.Env["STATIC_FILES_PATH"])
	require.Empty(t, app.Env["PENELOPE_PORT"], "let App Engine set PORT")
	require.Len(t, app.Handlers, 1)
	require.Equal(t, "/.*", app.Handlers[0].URL)
	require.Equal(t, "auto", app.Handlers[0].Script)
	require.Equal(t, "always", app.Handlers[0].Secure)
}
