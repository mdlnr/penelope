package main

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/ottogroup/penelope/internal/testdb"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/ottogroup/penelope/pkg/tasks"
)

func TestMain(m *testing.M) {
	os.Exit(testdb.Run(m, "../../resources/migrations"))
}

func TestHandler(t *testing.T) {
	for _, tt := range []struct {
		method, path, job string
		want              int
	}{
		{"GET", "/tick", "expected", http.StatusMethodNotAllowed},
		{"POST", "/tick", "", http.StatusForbidden},
		{"POST", "/tick", "wrong", http.StatusForbidden},
		{"POST", "/cleanup_expired_sinks", "expected", http.StatusNotFound},
		{"POST", "/tick", "expected", http.StatusNoContent},
		{"POST", "/tick", "expected", http.StatusInternalServerError},
	} {
		calls := 0
		h := newHandler("expected", func(ctx context.Context, now time.Time) error {
			calls++
			if _, ok := ctx.Deadline(); !ok {
				t.Fatal("unbounded tick")
			}
			if tt.want == http.StatusInternalServerError {
				return errors.New("test error")
			}
			return nil
		})
		r := httptest.NewRequest(tt.method, tt.path, nil)
		r.Header.Set("X-Penelope-Job", tt.job)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.want || (calls == 1) != (tt.want == 204 || tt.want == 500) {
			t.Errorf("%+v: status %d, calls %d", tt, w.Code, calls)
		}
	}
}

func TestDueTasks(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	counts := map[string]int{}
	base := []string{tasks.RetryProvisioning, tasks.PrepareBackupJobs, tasks.RunNewJobs, tasks.CheckJobsStatus, tasks.CheckOneShotBackupsStatus}
	for i := 0; i < 24*60; i++ {
		now := start.Add(time.Duration(i) * time.Minute)
		names := dueTasks(now, true)
		if !slices.Equal(names[:len(base)], base) {
			t.Fatalf("unexpected task order at %s: %v", now, names)
		}
		for _, name := range names {
			counts[name]++
		}
		disabled := dueTasks(now, false)
		if slices.Contains(disabled, tasks.CleanupTrashcans) || slices.Contains(disabled, tasks.CleanupExpiredSinks) {
			t.Fatal("cleanup scheduled without opt-in")
		}
	}
	for name, want := range map[string]int{
		tasks.CleanupTrashcans: 24, tasks.CleanupExpiredSinks: 6, tasks.Maintenance: 144,
		tasks.Reconcile: 1, tasks.CheckJobsStuck: 144, tasks.RescheduleJobsWithQuotaError: 24,
	} {
		if counts[name] != want {
			t.Errorf("%s scheduled %d times, want %d", name, counts[name], want)
		}
	}
}

func TestWorkerLockAndScope(t *testing.T) {
	ctx := t.Context()
	storage, err := service.NewStorageService(ctx, secret.NewEnvSecretProvider())
	if err != nil {
		t.Fatal(err)
	}
	db := storage.DB()
	if err := testdb.Verify(db); err != nil {
		t.Fatal(err)
	}
	const id = "39d7d0ac-761d-4c64-b695-ed097fe28fd7"
	if _, err := db.Exec("INSERT INTO backups (id,type,project,target_project,target_sink) VALUES (?, 'CloudStorage','test','test',?)", id, "bkp_gcs_"+id); err != nil {
		t.Fatal(err)
	}
	never := func() error { t.Fatal("unexpected dispatch"); return nil }
	called := false
	err = withWorkerLock(ctx, db, "test", func() error {
		called = true
		return withWorkerLock(ctx, db, "test", never)
	})
	if err != nil || !called {
		t.Fatalf("first tick: called=%v, error=%v", called, err)
	}
	if err := withWorkerLock(ctx, db, "another", never); err == nil {
		t.Fatal("accepted foreign project")
	}
	if _, err := db.Exec("UPDATE backups SET target_sink = 'source' WHERE id = ?", id); err != nil {
		t.Fatal(err)
	}
	if err := withWorkerLock(ctx, db, "test", never); err == nil {
		t.Fatal("accepted source bucket as destination")
	}
}
