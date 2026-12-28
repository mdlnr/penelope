package rest

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service/gcs"
	"github.com/stretchr/testify/require"
	"go.yaml.in/yaml/v4"
)

func TestComposeLocalProjectSelectionAndCreation(t *testing.T) {
	ctx := t.Context()
	const root = "../../.."
	data, err := os.ReadFile(filepath.Join(root, "docker-compose.yaml"))
	require.NoError(t, err)
	var compose struct {
		Services map[string]struct {
			Workdir     string `yaml:"working_dir"`
			Environment map[string]string
		}
	}
	require.NoError(t, yaml.Unmarshal(data, &compose))
	app := compose.Services["penelope"]
	env := app.Environment
	// Import only provider settings. The test database remains isolated.
	for _, key := range []string{"IS_PROVIDER_LOCAL", "DEFAULT_USER_PRINCIPAL_PROVIDER_FILE_PATH",
		"DEFAULT_GCP_SOURCE_PROJECT_PROVIDER_FILE_PATH", "DEFAULT_BACKUP_SINK_PROVIDER_FOR_PROJECT_FILE_PATH"} {
		require.NotEmpty(t, env[key], key)
		t.Setenv(key, env[key])
	}
	require.Equal(t, "true", env["IS_PROVIDER_LOCAL"])
	dir, ok := strings.CutPrefix(env["DEFAULT_PROVIDER_BUCKET"], app.Workdir+"/")
	require.True(t, ok)
	t.Setenv("DEFAULT_PROVIDER_BUCKET", filepath.Join(root, dir))
	t.Setenv("SET_TEST_USER", "test@example.com")
	require.Contains(t, env["SET_TEST_USER"], "SET_TEST_USER")
	require.Contains(t, env["DEV_MODE"], "DEV_MODE")
	require.Equal(t, app.Workdir+"/frontend/dist", env["STATIC_FILES_PATH"])

	// Any attempt to fetch the YAML mappings over GCS must fail.
	reader := &gcs.MockGcsClient{ClientInitialized: true, ShouldFail: true}
	users, err := provider.NewDefaultUserProvider(ctx, reader)
	require.NoError(t, err)
	sources, err := provider.NewDefaultSourceGCPBackupProvider(ctx, reader)
	require.NoError(t, err)
	sinks, err := provider.NewDefaultGCPBackupProvider(ctx, reader)
	require.NoError(t, err)
	principals, err := auth.NewPrincipalRetriever(users)
	require.NoError(t, err)
	middleware, err := auth.NewAuthenticationMiddleware(auth.NewEmptyTokenValidator(), principals)
	require.NoError(t, err)
	tokens := &MockImpersonatedTokenConfigProvider{TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com"}
	secrets := secret.NewEnvSecretProvider()
	httpMockHandler.Start()
	defer httpMockHandler.Stop()
	server := httptest.NewServer(NewRestAPI(createBuilder(sinks, tokens, secrets, sources), middleware, tokens, secrets))
	defer server.Close()
	httpMockHandler.RegisterLocalServer(server.URL)
	const project = "test-penelope"
	res, raw := get(t, server, "/api/sourceProject/"+project)
	require.Equal(t, http.StatusOK, res.StatusCode, raw)
	var selected requestobjects.SourceProjectGetResponse
	require.NoError(t, json.Unmarshal([]byte(raw), &selected))
	require.Equal(t, provider.A1Irrelevant, selected.SourceProject.AvailabilityClass)
	require.Equal(t, "test@example.com", selected.SourceProject.DataOwner)

	res, body := post(t, server, buildBackupRequestPath(), requestobjects.CreateRequest{
		Project: project, Type: "bIgQuErY", Strategy: "sNaPsHoT",
		TargetOptions:          requestobjects.TargetOptions{Region: "europe-west1"},
		BigQueryOptions:        requestobjects.BigQueryOptions{Dataset: "demo_delete_me_backup_target", Table: []string{"bq_tables_storage_statistics"}},
		RecoveryPointObjective: 22, RecoveryTimeObjective: 22,
	})
	require.Equal(t, http.StatusCreated, res.StatusCode, string(body))
	var created requestobjects.BackupResponse
	require.NoError(t, json.Unmarshal(body, &created))
	t.Cleanup(func() { require.NoError(t, deleteBackup(created.ID)) })
	require.Equal(t, "test-penelope-backup", created.SinkProject)
	require.Equal(t, repository.NotStarted.String(), created.Status)
	require.Equal(t, repository.BigQuery.String(), created.Type)
	require.Equal(t, repository.Snapshot.String(), created.Strategy)
	require.Equal(t, selected.SourceProject.DataOwner, created.DataOwner)
}
