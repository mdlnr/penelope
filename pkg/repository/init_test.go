package repository

import (
	"context"
	"os"
	"testing"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/internal/testdb"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "../../resources/migrations"))
}

func TestDatabaseIsolationRejectsOtherDatabases(t *testing.T) {
	store, err := service.NewStorageService(t.Context(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	require.NoError(t, testdb.Verify(store.DB()))

	options := *store.DB().Options()
	options.Database = "postgres"
	other := pg.Connect(&options)
	defer other.Close()
	// Even a matching environment value cannot authorize an existing database.
	t.Setenv("POSTGRES_DB", options.Database)
	require.ErrorContains(t, testdb.Verify(other), "refusing to modify")
}

func prepareTest(t *testing.T) (context.Context, *service.Service) {
	t.Helper()
	ctx := t.Context()
	store, err := service.NewStorageService(ctx, secret.NewEnvSecretProvider())
	require.NoError(t, err)
	require.NoError(t, testdb.Verify(store.DB()))
	_, err = store.DB().ExecContext(ctx, `
		TRUNCATE backup_maintenance_tasks, source_trashcan, source_metadata_jobs,
		         source_metadata, jobs, backups RESTART IDENTITY
	`)
	require.NoError(t, err)
	return ctx, store
}

func setDatabase(client *service.Service, backups []Backup, jobs []Job, metadata []SourceMetadata, smjs []SourceMetadataJob) error {
	for _, b := range backups {
		if _, err := client.DB().Model(&b).Insert(); err != nil {
			return err
		}
	}

	for _, job := range jobs {
		if _, err := client.DB().Model(&job).Insert(); err != nil {
			return err
		}
	}

	for _, data := range metadata {
		if _, err := client.DB().Model(&data).Insert(); err != nil {
			return err
		}
	}

	for _, smj := range smjs {
		if _, err := client.DB().Model(&smj).Insert(); err != nil {
			return err
		}
	}

	return nil
}
