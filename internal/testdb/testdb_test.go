package testdb

import (
	"testing"

	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/stretchr/testify/require"
)

func TestConfigureIgnoresApplicationDatabase(t *testing.T) {
	t.Setenv("POSTGRES_SOCKET", "/cloudsql/application/.s.PGSQL.5432")
	t.Setenv("POSTGRES_DB", "application")
	t.Setenv("PENELOPE_TEST_POSTGRES_DB", "existing")
	for _, key := range []string{"HOST", "PORT", "USER", "PASSWORD"} {
		t.Setenv("POSTGRES_"+key, "application")
		t.Setenv("PENELOPE_TEST_POSTGRES_"+key, "")
	}
	t.Setenv("PENELOPE_TEST_POSTGRES_PORT", "15432")

	require.NoError(t, configure())
	opts, err := service.DefaultConnectionOptions(t.Context(), secret.NewEnvSecretProvider())
	require.NoError(t, err)
	require.Empty(t, opts.Socket)
	require.Equal(t, "127.0.0.1", opts.Host)
	require.Equal(t, "15432", opts.Port)
	require.Equal(t, "backupuser", opts.User)
	require.Equal(t, "backupuserpassword", opts.Password)
	require.Regexp(t, "^penelope_test_[0-9a-f-]{36}$", opts.Database)
}
