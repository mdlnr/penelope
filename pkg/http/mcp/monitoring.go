package mcp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-pg/pg/v10"
	"github.com/google/uuid"
	"github.com/ottogroup/penelope/pkg/http/auth"
	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
)

var projectName = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

type projectInput struct {
	Project string `json:"project" jsonschema:"Exact source Google Cloud project ID"`
}

func (in projectInput) scope() string {
	if projectName.MatchString(in.Project) {
		return in.Project
	}
	return ""
}

type backupInput struct {
	BackupID string `json:"backup_id" jsonschema:"Backup UUID returned by list_backups"`
}

func validID(s string) bool {
	id, err := uuid.Parse(s)
	return err == nil && id != uuid.Nil && id.String() == s
}

func (in backupInput) scope() string {
	if validID(in.BackupID) {
		return in.BackupID
	}
	return ""
}

func (t tools) readProject(ctx context.Context, in projectInput, read func(repository.Inspection) error) error {
	if in.scope() == "" || !auth.CheckRequestIsAllowed(principal(ctx), requestobjects.Listing, in.Project) {
		return unavailable
	}
	return t.inspect(ctx, read)
}

// Restrict even the first lookup to projects readable by this identity, then
// check the actual row before fetching jobs. Never authorize by a client cursor.
func (t tools) readBackup(ctx context.Context, in backupInput, op requestobjects.RequestType, read func(repository.Inspection, repository.Backup) error) error {
	p := principal(ctx)
	if in.scope() == "" || p == nil {
		return unavailable
	}
	var allowed []string
	for _, binding := range p.RoleBindings {
		if binding.Project != "" && auth.CheckRequestIsAllowed(p, op, binding.Project) {
			allowed = append(allowed, binding.Project)
		}
	}
	if len(allowed) == 0 {
		return unavailable
	}
	return t.inspect(ctx, func(r repository.Inspection) error {
		b, err := r.Backup(in.BackupID, allowed)
		if errors.Is(err, pg.ErrNoRows) {
			return unavailable
		}
		if err != nil {
			return err
		}
		if b.ID != in.BackupID || !auth.CheckRequestIsAllowed(p, op, b.SourceProject) {
			return unavailable
		}
		return read(r, b)
	})
}

const (
	badPage toolError = "Use a zero-based page, a size of 1 to 100 and a valid cursor."
	badTime toolError = "Use an RFC 3339 timestamp no later than now."
)

func pageSize(size int) (int, error) {
	if size == 0 {
		return 25, nil
	}
	if size < 1 || size > 100 {
		return 0, badPage
	}
	return size, nil
}

func timestamp(s string, fallback, now time.Time) (time.Time, error) {
	if s == "" {
		return fallback, nil
	}
	v, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || v.After(now) || v.Year() < 1 {
		return time.Time{}, badTime
	}
	return v.UTC(), nil
}

// Cursors are positions only. Scope and permissions are checked on each call.
func cursor(scope, position string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(scope + "\n" + position))
}

func position(scope, value string) (string, error) {
	if value == "" {
		return "", nil
	}
	if len(value) > 2048 {
		return "", badPage
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	v, ok := strings.CutPrefix(string(raw), scope+"\n")
	if err != nil || !ok || v == "" {
		return "", badPage
	}
	return v, nil
}

func offset(scope, value string) (int, error) {
	if value == "" {
		return 0, nil
	}
	v, err := position(scope, value)
	n, parseErr := strconv.Atoi(v)
	if err != nil || parseErr != nil || n < 1 || n > 1_000_000 {
		return 0, badPage
	}
	return n, nil
}

type result struct {
	AsOf     time.Time `json:"as_of"`
	Summary  string    `json:"summary"`
	Warnings []string  `json:"warnings,omitempty"`
}

type backup struct {
	ID              string                  `json:"backup_id"`
	Project         string                  `json:"project"`
	Type            repository.BackupType   `json:"type"`
	Source          string                  `json:"source"`
	State           repository.BackupStatus `json:"state"`
	Strategy        repository.Strategy     `json:"strategy"`
	NativeSnapshots bool                    `json:"native_snapshots"`
	OneTime         bool                    `json:"one_time"`
	IntervalHours   uint                    `json:"schedule_interval_hours"`
	RetentionDays   uint                    `json:"configured_lifetime_days"`
	Region          string                  `json:"configured_region,omitempty"`
	DualRegion      string                  `json:"configured_dual_region,omitempty"`
	RPOHours        int                     `json:"rpo_hours"`
	LastScheduled   string                  `json:"last_scheduled,omitempty"`
	Created         string                  `json:"created_at,omitempty"`
	Deleted         string                  `json:"deleted_at,omitempty"`
}

func utc(v time.Time) string {
	if v.IsZero() {
		return ""
	}
	return v.UTC().Format(time.RFC3339Nano)
}

func summary(b repository.Backup) backup {
	v := backup{ID: b.ID, Project: b.SourceProject, Source: b.Dataset, Type: b.Type, State: b.Status, Strategy: b.Strategy,
		NativeSnapshots: b.UseNativeTableSnapshots, OneTime: b.IsOneshot(), IntervalHours: b.FrequencyInHours,
		RetentionDays: b.SnapshotOptions.LifetimeInDays, RPOHours: b.RecoveryPointObjective, Region: b.Region, DualRegion: b.DualRegion,
		LastScheduled: utc(b.LastScheduledTime), Created: utc(b.CreatedTimestamp), Deleted: utc(b.DeletedTimestamp)}
	if b.Type == repository.CloudStorage {
		v.Source = b.Bucket
	}
	if b.Strategy == repository.Mirror {
		v.IntervalHours = 1
		v.RetentionDays = b.MirrorOptions.LifetimeInDays
	}
	return v
}

type listInput struct {
	projectInput
	Type   repository.BackupType   `json:"type,omitempty" jsonschema:"BigQuery or CloudStorage"`
	State  repository.BackupStatus `json:"state,omitempty" jsonschema:"NotStarted, Prepared, Finished, Paused, ToDelete, BackupDeleted or BackupSourceDeleted"`
	Cursor string                  `json:"cursor,omitempty"`
	Size   int                     `json:"size,omitempty" jsonschema:"Page size from 1 to 100, default 25"`
}

type inventory struct {
	result
	Backups []backup `json:"backups"`
	Next    string   `json:"next_cursor,omitempty"`
}

func (t tools) listBackups(ctx context.Context, in listInput) (inventory, error) {
	out := inventory{result: result{AsOf: t.now()}, Backups: []backup{}}
	size, err := pageSize(in.Size)
	if err != nil {
		return out, err
	}
	switch in.State {
	case "", repository.NotStarted, repository.Prepared, repository.Finished, repository.Paused, repository.ToDelete, repository.BackupDeleted, repository.BackupSourceDeleted:
	default:
		return out, toolError("Invalid backup state.")
	}
	if in.Type != "" && !slices.Contains(repository.BackupTypes, in.Type) {
		return out, toolError("Invalid backup type.")
	}
	scope := fmt.Sprintf("inventory/%s/%s/%s", in.Project, in.Type, in.State)
	after, err := position(scope, in.Cursor)
	if err != nil || (after != "" && !validID(after)) {
		return out, badPage
	}
	err = t.readProject(ctx, in.projectInput, func(r repository.Inspection) error {
		rows, err := r.Backups(in.Project, in.Type, in.State, after, size+1)
		if err != nil {
			return err
		}
		for _, b := range rows[:min(size, len(rows))] {
			out.Backups = append(out.Backups, summary(b))
		}
		if len(rows) > size {
			out.Next = cursor(scope, rows[size-1].ID)
		}
		out.Summary = fmt.Sprintf("%d backups on this page. Lifecycle state alone does not establish health.", len(out.Backups))
		return nil
	})
	return out, err
}

type detailInput struct {
	backupInput
	Statuses []repository.JobStatus `json:"statuses,omitempty" jsonschema:"Filter by NotScheduled, Scheduled, Pending, Error, FinishedOk, FinishedError, FinishedQuotaError or JobDeleted"`
	Page     int                    `json:"page,omitempty" jsonschema:"Zero-based job page"`
	Size     int                    `json:"size,omitempty" jsonschema:"Page size from 1 to 100, default 25"`
}

type job struct {
	ID      string               `json:"job_id"`
	Source  string               `json:"source"`
	Status  repository.JobStatus `json:"status"`
	Created string               `json:"created_at"`
	Updated string               `json:"updated_at,omitempty"`
	Deleted string               `json:"deleted_at,omitempty"`
}

type detail struct {
	result
	Backup  backup `json:"backup"`
	Jobs    []job  `json:"jobs"`
	Page    int    `json:"page"`
	HasMore bool   `json:"has_more"`
	Total   int    `json:"total_jobs_all_statuses"`
}

func (t tools) getBackup(ctx context.Context, in detailInput) (detail, error) {
	out := detail{result: result{AsOf: t.now()}, Page: in.Page, Jobs: []job{}}
	size, err := pageSize(in.Size)
	if err != nil || in.Page < 0 || in.Page > 1_000_000/size {
		return out, badPage
	}
	for _, status := range in.Statuses {
		if !slices.Contains(repository.JobStatuses, status) {
			return out, toolError("Invalid job status.")
		}
	}
	err = t.readBackup(ctx, in.backupInput, requestobjects.Getting, func(r repository.Inspection, b repository.Backup) error {
		jobs, total, err := r.Jobs(b.ID, in.Statuses, repository.Page{Size: size, Number: in.Page})
		if err != nil {
			return err
		}
		out.Backup = summary(b)
		out.Total = total
		out.HasMore = len(jobs) > size
		for _, j := range jobs[:min(size, len(jobs))] {
			out.Jobs = append(out.Jobs, job{j.ID, j.Source, j.Status, utc(j.CreatedTimestamp), utc(j.UpdatedTimestamp), utc(j.DeletedTimestamp)})
		}
		out.Summary = fmt.Sprintf("%d matching jobs on this page. %d jobs across all statuses.", len(out.Jobs), total)
		if b.Type == repository.CloudStorage {
			out.Warnings = []string{transferWarning}
		}
		return nil
	})
	return out, err
}

const transferWarning = "A reported Storage Transfer success does not confirm the operation or the objects copied."

type healthInput struct {
	projectInput
	Since  string `json:"since,omitempty" jsonschema:"RFC 3339 start for recent failures, default 24 hours ago. Older unresolved issues are included."`
	Cursor string `json:"cursor,omitempty"`
	Size   int    `json:"size,omitempty" jsonschema:"Page size from 1 to 100, default 25"`
}

type healthReport struct {
	result
	Since   time.Time                 `json:"since"`
	Totals  repository.HealthTotals   `json:"project_totals"`
	Sources []repository.SourceHealth `json:"sources"`
	Next    string                    `json:"next_cursor,omitempty"`
}

func (t tools) health(ctx context.Context, in healthInput) (healthReport, error) {
	out := healthReport{result: result{AsOf: t.now()}, Sources: []repository.SourceHealth{}}
	size, err := pageSize(in.Size)
	if err != nil {
		return out, err
	}
	out.Since, err = timestamp(in.Since, out.AsOf.Add(-24*time.Hour), out.AsOf)
	if err != nil {
		return out, err
	}
	scope := "health/" + in.Project + "/" + in.Since
	start, err := offset(scope, in.Cursor)
	if err != nil {
		return out, err
	}
	err = t.readProject(ctx, in.projectInput, func(r repository.Inspection) error {
		report, err := r.Health(repository.HealthFilter{
			Projects: []string{in.Project}, Since: out.Since, AsOf: out.AsOf, Offset: start, Limit: size,
		})
		if err != nil {
			return err
		}
		if len(report.Sources) > 0 {
			out.Totals = report.Totals
			for _, row := range report.Sources {
				out.Sources = append(out.Sources, row.SourceHealth)
			}
			if start+len(report.Sources) < out.Totals.TotalRows {
				out.Next = cursor(scope, strconv.Itoa(start+len(report.Sources)))
			}
		} else if start != 0 {
			return badPage
		}
		v := out.Totals
		out.Summary = fmt.Sprintf("%d backups, %d sources with unresolved failures, %d stuck jobs, %d overdue schedules. %d sources at RPO risk and %d with unknown RPO coverage.",
			v.TotalBackups, v.UnresolvedSources, v.StuckJobs, v.OverdueBackups, v.AtRiskSources, v.UnknownSources)
		out.Warnings = []string{"Metadata only. Inventory, partitions and capture times are unverified. RPO uses job creation time. Unchanged mirrors may have no recent job."}
		for _, row := range out.Sources {
			if row.Type == repository.CloudStorage {
				out.Warnings = append(out.Warnings, transferWarning)
				break
			}
		}
		return nil
	})
	return out, err
}
