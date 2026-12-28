package rest

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/http/auth/model"
	"github.com/ottogroup/penelope/pkg/http/impersonate"
	"github.com/ottogroup/penelope/pkg/http/mock"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func restAPIFactoryWithRealFactory(t *testing.T, principalRoleBindings []model.ProjectRoleBinding, backupProvider provider.SinkGCPProjectProvider, tokenSourceProvider impersonate.TargetPrincipalForProjectProvider, sourceGCPProjectProvider provider.SourceGCPProjectProvider) *httptest.Server {
	emptyTokenValidator := auth.NewEmptyTokenValidator()
	authenticationMiddleware, err := auth.NewAuthenticationMiddleware(emptyTokenValidator, givenDefaultPrincipalRetrieverWithRoles(principalRoleBindings))
	if err != nil {
		t.Error("expected", "instance of AuthenticationMiddleware can be created", "got", fmt.Sprintf("error: %s", err))
		os.Exit(1)
	}
	app := NewRestAPI(createBuilder(backupProvider, tokenSourceProvider, secret.NewEnvSecretProvider(), sourceGCPProjectProvider), authenticationMiddleware, nil, secret.NewEnvSecretProvider())
	return httptest.NewServer(authenticationMiddleware.AddAuthentication(app.ServeHTTP))
}

func TestCreateSnapshotRequestOneShot(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()

	mockBackupProvider := &mockBackupProvider{
		Backup: "gcp-project-backup",
		Error:  nil,
	}

	tokenConfigProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	s := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{
		Role:    model.Owner,
		Project: defaultProjectID,
	}}, mockBackupProvider, tokenConfigProvider, mockSourceTokenProvider)
	defer s.Close()
	httpMockHandler.RegisterLocalServer(s.URL)

	body := requestobjects.CreateRequest{
		Strategy: "snapshot",
		Type:     "bigquery",
		Project:  defaultProjectID,
		TargetOptions: requestobjects.TargetOptions{
			Region: "europe-west1",
		},
		BigQueryOptions: requestobjects.BigQueryOptions{
			Dataset: "demo_delete_me_backup_target",
			Table:   []string{"bq_tables_storage_statistics"},
		},
		RecoveryPointObjective: 22,
		RecoveryTimeObjective:  22,
	}

	repo, err := repository.NewBackupRepository(t.Context(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	for _, status := range []repository.BackupStatus{repository.NotStarted, repository.Provisioning} {
		t.Run(status.String(), func(t *testing.T) {
			if status == repository.Provisioning {
				httpMockHandler.Register(mock.NewMockedHTTPRequest("POST", "/storage/v1/b",
					"HTTP/1.1 403 Forbidden\r\nContent-Type: application/json\r\n\r\n"+`{"error":{"code":403,"message":"bucket creation denied"}}`))
				defer httpMockHandler.Register(mock.SinkCreatedHTTPpMock)
			}
			resp, responseBody := post(t, s, buildBackupRequestPath(), body)
			require.Equal(t, http.StatusCreated, resp.StatusCode, responseBody)
			var entity requestobjects.BackupResponse
			require.NoError(t, json.Unmarshal(responseBody, &entity))
			require.NotEmpty(t, entity.ID)
			t.Cleanup(func() { require.NoError(t, deleteBackup(entity.ID)) })
			require.NotEmpty(t, entity.TargetOptions.StorageClass)
			require.NotEmpty(t, entity.Sink)
			require.NotEmpty(t, entity.CreatedTimestamp)
			require.Empty(t, entity.UpdatedTimestamp)
			require.Empty(t, entity.DeletedTimestamp)
			require.Equal(t, status.String(), entity.Status)

			saved, err := repo.GetBackup(t.Context(), entity.ID)
			require.NoError(t, err)
			require.Equal(t, status, saved.Status)
			require.Equal(t, repository.BigQuery, saved.Type)
			require.Equal(t, status == repository.NotStarted, saved.CanSchedule())
			scheduled, err := repo.GetScheduledBackups(t.Context(), repository.BigQuery)
			require.NoError(t, err)
			var found bool
			for _, b := range scheduled {
				if b.ID == entity.ID {
					found = true
				}
			}
			require.Equal(t, status == repository.NotStarted, found)
		})
	}
}

func TestCreateSnapshotRequest_WithTTL(t *testing.T) {
	httpMockHandler.Start()
	defer httpMockHandler.Stop()

	mockBackupProvider := &mockBackupProvider{
		Backup: "gcp-project-backup",
		Error:  nil,
	}

	mockTokenConfigProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	s := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{
		Role:    model.Owner,
		Project: defaultProjectID,
	}}, mockBackupProvider, mockTokenConfigProvider, mockSourceTokenProvider)
	defer s.Close()
	httpMockHandler.RegisterLocalServer(s.URL)

	body := requestobjects.CreateRequest{
		Strategy: "snapshot",
		Type:     "bigquery",
		Project:  defaultProjectID,
		TargetOptions: requestobjects.TargetOptions{
			Region: "europe-west1",
		},
		SnapshotOptions: requestobjects.SnapshotOptions{
			LifetimeInDays: 1,
		},
		BigQueryOptions: requestobjects.BigQueryOptions{
			Dataset: "demo_delete_me_backup_target",
			Table:   []string{"bq_tables_storage_statistics"},
		},
		RecoveryPointObjective: 22,
		RecoveryTimeObjective:  22,
	}

	resp, responseBody := post(t, s, buildBackupRequestPath(), body)
	assert.Equal(t, http.StatusCreated, resp.StatusCode)

	var entity requestobjects.BackupResponse
	err := json.Unmarshal(responseBody, &entity)
	require.NoError(t, err, "response body be json formated")

	defer func() { deleteBackup(entity.ID) }()
	assert.NotEqual(t, entity.CreateRequest.SnapshotOptions.LifetimeInDays, -1, "response entity should have LifetimeInDays of 1")
}

func TestCreateSnapshotRequestOneShot_DatasetNotExisting(t *testing.T) {
	defer httpMockHandler.Stop()
	httpMockHandler.Start()

	mockBackupProvider := &mockBackupProvider{
		Backup: "gcp-project-backup",
		Error:  nil,
	}

	mockTokenConfigProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	s := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{
		Role:    model.Owner,
		Project: defaultProjectID,
	}}, mockBackupProvider, mockTokenConfigProvider, mockSourceTokenProvider)
	defer s.Close()
	httpMockHandler.RegisterLocalServer(s.URL)

	body := requestobjects.CreateRequest{
		Strategy: "snapshot",
		Type:     "bigquery",
		Project:  defaultProjectID,
		TargetOptions: requestobjects.TargetOptions{
			Region: "europe-west1",
		},
		BigQueryOptions: requestobjects.BigQueryOptions{
			Dataset: "unknown-dataset",
			Table:   []string{"bq_tables_storage_statistics"},
		},
		RecoveryPointObjective: 22,
		RecoveryTimeObjective:  22,
	}

	resp, _ := post(t, s, buildBackupRequestPath(), body)
	assert.Equal(t, http.StatusPreconditionFailed, resp.StatusCode)
}

func TestCreateSnapshotRequestOneShot_InsufficientPermissions(t *testing.T) {
	defer httpMockHandler.Stop()
	httpMockHandler.Start()

	mockBackupProvider := &mockBackupProvider{
		Backup: "gcp-project-backup",
		Error:  nil,
	}

	mockTokenConfigProvider := &MockImpersonatedTokenConfigProvider{
		TargetPrincipal: "backup-project@local-test-prod.iam.gserviceaccount.com",
		Error:           nil,
	}

	s := restAPIFactoryWithRealFactory(t, []model.ProjectRoleBinding{{
		Role:    model.Viewer,
		Project: defaultProjectID,
	}}, mockBackupProvider, mockTokenConfigProvider, mockSourceTokenProvider)
	defer s.Close()
	httpMockHandler.RegisterLocalServer(s.URL)

	body := requestobjects.CreateRequest{
		Strategy: "snapshot",
		Type:     "bigquery",
		Project:  defaultProjectID,
		TargetOptions: requestobjects.TargetOptions{
			Region: "europe-west1",
		},
		BigQueryOptions: requestobjects.BigQueryOptions{
			Dataset: "not-allowed-dataset",
			Table:   []string{"bq_tables_storage_statistics"},
		},
		RecoveryPointObjective: 22,
		RecoveryTimeObjective:  22,
	}

	resp, _ := post(t, s, buildBackupRequestPath(), body)
	assert.Equal(t, http.StatusPreconditionFailed, resp.StatusCode)
}
