package service

import (
	"context"
	"testing"

	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/stretchr/testify/assert"
)

func TestCredentialsReader_NoEnv_POSTGRES_HOST(t *testing.T) {
	t.Setenv("POSTGRES_SOCKET", "")
	t.Setenv("POSTGRES_HOST", "")
	t.Setenv("POSTGRES_USER", "sql_user")
	t.Setenv("POSTGRES_DB", "sql_db")

	_, err := NewStorageService(context.Background(), secret.NewEnvSecretProvider())
	assert.Error(t, err)
}

func TestCredentialsReader_NoEnv_For_User(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "127.0.0.1")
	t.Setenv("POSTGRES_USER", "")
	t.Setenv("POSTGRES_DB", "sql_db")

	_, err := NewStorageService(context.Background(), secret.NewEnvSecretProvider())
	assert.Error(t, err)
}

func TestCredentialsReader_NoEnv_For_DB(t *testing.T) {
	t.Setenv("POSTGRES_HOST", "127.0.0.1")
	t.Setenv("POSTGRES_USER", "sql_user")
	t.Setenv("POSTGRES_DB", "")

	_, err := NewStorageService(context.Background(), secret.NewEnvSecretProvider())
	assert.Error(t, err)
}
