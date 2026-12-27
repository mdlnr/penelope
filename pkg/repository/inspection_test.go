package repository

import (
	"testing"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestInspectionTransaction(t *testing.T) {
	ctx := t.Context()
	storage, err := service.NewStorageServiceWithConnectionOptions(ctx, getTestConnectOptions())
	require.NoError(t, err)
	inspect := NewInspection(storage.DB())
	err = inspect(ctx, func(reader Inspection) error {
		tx := reader.(inspection).tx
		var mode, isolation, timeout string
		_, err := tx.QueryOneContext(ctx, pg.Scan(&mode, &isolation, &timeout),
			"SELECT current_setting('transaction_read_only'), current_setting('transaction_isolation'), current_setting('statement_timeout')")
		require.NoError(t, err)
		require.Equal(t, "on", mode)
		require.Equal(t, "repeatable read", isolation)
		require.Equal(t, "5s", timeout)
		// No rows match even if the guard were to regress.
		_, err = tx.ExecContext(ctx, "UPDATE backups SET status = status WHERE false")
		return err
	})
	var pgErr pg.Error
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, "25006", pgErr.Field('C'), "PostgreSQL must reject even a zero-row write")
}
