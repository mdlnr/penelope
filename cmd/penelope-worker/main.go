// Command penelope-worker runs in a private Cloud Run service. Require
// authenticated invocations from the scheduler service account at ingress.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/ottogroup/penelope/pkg/config"
	"github.com/ottogroup/penelope/pkg/provider"
	"github.com/ottogroup/penelope/pkg/secret"
	"github.com/ottogroup/penelope/pkg/service"
	"github.com/ottogroup/penelope/pkg/tasks"
)

func main() {
	if err := flag.Set("logtostderr", "true"); err != nil {
		log.Fatal(err)
	}
	flag.Parse()
	job := os.Getenv("PENELOPE_SCHEDULER_JOB")
	project := config.GCPProjectId.GetOrDefault("")
	if job == "" || project == "" {
		log.Fatal("PENELOPE_SCHEDULER_JOB and GCP_PROJECT_ID are required")
	}
	cleanup := os.Getenv("PENELOPE_ENABLE_CLEANUP") == "true"
	credentials := secret.NewEnvSecretProvider()
	tokens := provider.NewDefaultImpersonatedTokenConfigProvider()
	storage, err := service.NewStorageService(context.Background(), credentials)
	if err != nil {
		log.Fatal(err)
	}

	handler := newHandler(job, func(ctx context.Context, now time.Time) error {
		return withWorkerLock(ctx, storage.DB(), project, func() error {
			for _, name := range dueTasks(now, cleanup) {
				if err := tasks.RunTaskContext(ctx, name, tokens, credentials); err != nil {
					return fmt.Errorf("%s: %w", name, err)
				}
			}
			return nil
		})
	})
	server := &http.Server{
		Addr:              ":" + config.PlatformPort.GetOrDefault("8080"),
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func newHandler(job string, tick func(context.Context, time.Time) error) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /tick", func(w http.ResponseWriter, r *http.Request) {
		// Cloud Run IAM authenticates the caller. Also reject accidental
		// invocation by a different job using the same service account.
		if job == "" || r.Header.Get("X-Penelope-Job") != job {
			http.Error(w, "unexpected scheduler job", http.StatusForbidden)
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), 8*time.Minute)
		defer cancel()
		if err := tick(ctx, time.Now().UTC()); err != nil {
			log.Printf("worker: %v", err)
			http.Error(w, "worker failed", http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	return mux
}

// Hold one connection for the lock only. Tasks commit their own transactions,
// so a status check can observe the preceding dispatch in the same request.
func withWorkerLock(ctx context.Context, db *pg.DB, project string, run func() error) error {
	return db.RunInTransaction(ctx, func(tx *pg.Tx) error {
		var locked bool
		if _, err := tx.QueryOneContext(ctx, pg.Scan(&locked),
			"SELECT pg_try_advisory_xact_lock(hashtext('penelope-worker'))"); err != nil || !locked {
			return err
		}
		// This worker is for a single project. Refuse to act on a database
		// containing foreign or non-Penelope targets, including deleted rows.
		var unsafe bool
		_, err := tx.QueryOneContext(ctx, pg.Scan(&unsafe), `SELECT EXISTS (
			SELECT 1 FROM backups WHERE project IS DISTINCT FROM ?
			OR target_project IS DISTINCT FROM ?
			OR id !~ '^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$'
			OR target_sink IS NULL OR target_sink IS DISTINCT FROM
				CASE type WHEN 'BigQuery' THEN 'bkp_bq_' || id
				          WHEN 'CloudStorage' THEN 'bkp_gcs_' || id END
		)`, project, project)
		if err != nil {
			return err
		}
		if unsafe {
			return errors.New("backup outside configured project or unexpected destination")
		}
		return run()
	})
}

func dueTasks(now time.Time, cleanup bool) []string {
	hour, minute, _ := now.UTC().Clock()
	// Preparation already enforces the interval and claims each hourly
	// slot once. Polling every minute also starts newly created backups.
	names := []string{tasks.RetryProvisioning, tasks.PrepareBackupJobs, tasks.RunNewJobs, tasks.CheckJobsStatus, tasks.CheckOneShotBackupsStatus}
	if minute%10 == 0 {
		names = append(names, tasks.Maintenance, tasks.CheckJobsStuck)
	}
	if minute == 30 {
		names = append(names, tasks.RescheduleJobsWithQuotaError)
		if cleanup && hour%4 == 0 {
			names = append(names, tasks.CleanupExpiredSinks)
		}
	}
	if cleanup && minute == 8 {
		names = append(names, tasks.CleanupTrashcans)
	}
	if hour == 0 && minute == 15 {
		names = append(names, tasks.Reconcile)
	}
	return names
}
