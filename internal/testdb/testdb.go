// Package testdb provisions a disposable PostgreSQL database for one test binary.
package testdb

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-pg/pg/v10"
	"github.com/google/uuid"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"golang.org/x/mod/semver"
)

var database = "penelope_test_" + uuid.NewString()

// Configure the environment before anything initializes the shared SQL pool.
// Never use the application's connection settings, including its Unix socket.
func configure() error {
	for key, fallback := range map[string]string{
		"POSTGRES_HOST": "127.0.0.1", "POSTGRES_PORT": "5432",
		"POSTGRES_USER": "backupuser", "POSTGRES_PASSWORD": "backupuserpassword",
	} {
		value := os.Getenv("PENELOPE_TEST_" + key)
		if value == "" {
			value = fallback
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	if err := os.Unsetenv("POSTGRES_SOCKET"); err != nil {
		return err
	}
	return os.Setenv("POSTGRES_DB", database)
}

// Verify checks the actual connection before migration or resetting fixtures.
func Verify(db *pg.DB) error {
	var current string
	if _, err := db.QueryOne(pg.Scan(&current), "SELECT current_database()"); err != nil {
		return err
	}
	if current != database {
		return errors.New("refusing to modify a database outside this test run")
	}
	return nil
}

// Run creates a new database, applies the repository migrations and drops only
// the database that this process successfully created.
func Run(m *testing.M, migrationDir string) (code int) {
	if err := configure(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	admin := pg.Connect(&pg.Options{
		Addr: os.Getenv("POSTGRES_HOST") + ":" + os.Getenv("POSTGRES_PORT"),
		User: os.Getenv("POSTGRES_USER"), Password: os.Getenv("POSTGRES_PASSWORD"),
		Database: "postgres",
	})
	defer admin.Close()
	if _, err := admin.Exec("CREATE DATABASE ? TEMPLATE template0", pg.Ident(database)); err != nil {
		fmt.Fprintln(os.Stderr, "creating disposable database (check PENELOPE_TEST_POSTGRES_* and CREATEDB):", err)
		return 1
	}
	defer func() {
		if _, err := admin.Exec("DROP DATABASE ?", pg.Ident(database)); err != nil {
			fmt.Fprintln(os.Stderr, "dropping disposable database:", err)
			code = 1
		}
	}()

	store, err := service.NewStorageService(context.Background(), secret.NewEnvSecretProvider())
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	defer store.Close()
	if err := migrate(store.DB(), migrationDir); err != nil {
		fmt.Fprintln(os.Stderr, "migrating disposable database:", err)
		return 1
	}
	return m.Run()
}

func migrate(db *pg.DB, dir string) error {
	if err := Verify(db); err != nil {
		return err
	}
	files, err := filepath.Glob(filepath.Join(dir, "V*__*.sql"))
	if err != nil || len(files) == 0 {
		return fmt.Errorf("no migrations found in %s", dir)
	}
	version := func(path string) string {
		v, _, _ := strings.Cut(filepath.Base(path), "__")
		return strings.ToLower(v)
	}
	slices.SortFunc(files, func(a, b string) int { return semver.Compare(version(a), version(b)) })
	for _, file := range files {
		sql, err := os.ReadFile(file)
		if err != nil {
			return err
		}
		if _, err := db.Exec(string(sql)); err != nil {
			return fmt.Errorf("%s: %w", file, err)
		}
	}
	return nil
}
