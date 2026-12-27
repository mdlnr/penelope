package mcp

import (
	"context"
	"fmt"
	"net"
	"regexp"
	"strings"
	"time"

	"github.com/ottogroup/penelope/pkg/repository"
	"github.com/ottogroup/penelope/pkg/requestobjects"
)

type pointInput struct {
	backupInput
	Source string `json:"source" jsonschema:"Exact job source, e.g. orders, orders$20261221 or the original bucket name"`
	Before string `json:"before,omitempty" jsonschema:"Exclusive RFC 3339 job creation cutoff for BigQuery. Supply the same cutoff for the preview."`
}

type pointsInput struct {
	pointInput
	Cursor string `json:"cursor,omitempty"`
	Size   int    `json:"size,omitempty" jsonschema:"Page size from 1 to 100, default 25"`
}

type pointList struct {
	result
	BackupID string                     `json:"backup_id"`
	Source   string                     `json:"source"`
	Before   string                     `json:"before,omitempty"`
	Points   []repository.RecoveryPoint `json:"points"`
	Next     string                     `json:"next_cursor,omitempty"`
}

type destination struct {
	Project string `json:"project,omitempty" jsonschema:"BigQuery rehearsal project ID"`
	Dataset string `json:"dataset,omitempty" jsonschema:"Separate rehearsal dataset"`
	Table   string `json:"table,omitempty" jsonschema:"New rehearsal table name"`
	Bucket  string `json:"bucket,omitempty" jsonschema:"Separate Cloud Storage bucket name without scheme or path"`
}

type planInput struct {
	pointInput
	JobID       string      `json:"job_id,omitempty" jsonschema:"Required for BigQuery. Pin one unambiguous job from list_recovery_points. Omit for Cloud Storage."`
	Prefix      string      `json:"prefix,omitempty" jsonschema:"Optional relative Cloud Storage folder ending with /"`
	Destination destination `json:"destination"`
}

type preview struct {
	result
	PreviewOnly bool                     `json:"preview_only"`
	BackupID    string                   `json:"backup_id"`
	Source      string                   `json:"source"`
	Before      string                   `json:"before,omitempty"`
	Evidence    repository.RecoveryPoint `json:"evidence"`
	Method      string                   `json:"method"`
	Artifact    string                   `json:"expected_artifact"`
	Region      string                   `json:"configured_region,omitempty"`
	DualRegion  string                   `json:"configured_dual_region,omitempty"`
	Exclude     []string                 `json:"exclude_prefixes,omitempty"`
	Destination destination              `json:"destination"`
	Checks      []string                 `json:"manual_checks"`
}

const (
	noPoint         toolError = "No eligible recovery point for this backup, source and cutoff."
	currentOnly     toolError = "Cloud Storage supports current copies only. Omit before and job_id. Historical generations are unverified."
	isolate         toolError = "Choose a separate rehearsal dataset or bucket, outside the source and backup sink."
	captureWarning            = "Job creation time is not capture time. A pre-incident data state is unverified. Only this exact source is covered."
	artifactWarning           = "Metadata only. Verify artifact existence, retention, location compatibility, permissions and destination collisions."
)

var (
	datasetName    = regexp.MustCompile(`^[a-zA-Z0-9_]{1,1000}$`)
	tableName      = regexp.MustCompile(`^[\pL\pN_-]+$`)
	bucketName     = regexp.MustCompile(`^[a-z0-9][a-z0-9._-]+[a-z0-9]$`)
	folder         = regexp.MustCompile(`^([\pL\pN._ -]+/)+$`)
	reservedBucket = regexp.MustCompile(`^goog|g[o0][o0]gle`)
)

func validBucket(name string) bool {
	if len(name) > 222 || !bucketName.MatchString(name) || net.ParseIP(name) != nil || reservedBucket.MatchString(name) {
		return false
	}
	for _, s := range strings.Split(name, ".") {
		if len(s) == 0 || len(s) > 63 {
			return false
		}
	}
	return true
}

func validTable(s string) bool { return len(s) <= 1024 && tableName.MatchString(s) }

func validSource(source string, native bool) bool {
	table, partition, hasPartition := strings.Cut(source, "$")
	if !validTable(table) {
		return false
	}
	if !hasPartition {
		return true
	}
	_, err := time.Parse("20060102", partition)
	return !native && err == nil
}

func (in pointInput) filter(b repository.Backup, now time.Time) (repository.PointFilter, error) {
	f := repository.PointFilter{Source: in.Source, AsOf: now, Before: now}
	if b.Status == repository.BackupDeleted || b.Status == repository.ToDelete || !b.DeletedTimestamp.IsZero() {
		return f, noPoint
	}
	switch b.Type {
	case repository.BigQuery:
		if !validSource(in.Source, b.UseNativeTableSnapshots) || !datasetName.MatchString(b.Dataset) {
			return f, noPoint
		}
		var err error
		f.Before, err = timestamp(in.Before, now, now)
		if err != nil {
			return f, err
		}
	case repository.CloudStorage:
		if in.Source != b.Bucket || !validBucket(b.Bucket) {
			return f, noPoint
		}
		if in.Before != "" {
			return f, currentOnly
		}
	default:
		return f, noPoint
	}
	return f, nil
}

func pointWarnings(b repository.Backup, points []repository.RecoveryPoint) []string {
	warnings := []string{artifactWarning}
	if b.Type == repository.BigQuery {
		warnings = append(warnings, captureWarning)
	} else {
		warnings = append(warnings, transferWarning, string(currentOnly))
	}
	if b.Status == repository.BackupSourceDeleted {
		warnings = append(warnings, "The original source is marked deleted.")
	}
	for _, p := range points {
		if p.LastFailure != nil && !p.LastFailure.Before(p.CreatedAt) {
			warnings = append(warnings, "A job for this source failed at or after a listed job time and before the cutoff.")
			break
		}
	}
	return warnings
}

func (t tools) listPoints(ctx context.Context, in pointsInput) (pointList, error) {
	out := pointList{result: result{AsOf: t.now()}, BackupID: in.BackupID, Source: in.Source, Points: []repository.RecoveryPoint{}}
	size, err := pageSize(in.Size)
	if err != nil {
		return out, err
	}
	scope := "points/" + in.BackupID + "/" + in.Source + "/" + in.Before
	after, err := position(scope, in.Cursor)
	if err != nil {
		return out, err
	}
	err = t.readBackup(ctx, in.backupInput, requestobjects.Restoring, func(r repository.Inspection, b repository.Backup) error {
		filter, err := in.filter(b, out.AsOf)
		if err != nil {
			return err
		}
		if after != "" {
			created, id, ok := strings.Cut(after, "|")
			at, err := time.Parse(time.RFC3339Nano, created)
			if b.Type != repository.BigQuery || !ok || !validID(id) || err != nil || !at.Before(filter.Before) {
				return badPage
			}
			filter.AfterTime, filter.AfterID = at, id
		}
		filter.Limit = size + 1
		if b.Type == repository.CloudStorage {
			filter.Limit = 1
		}
		rows, err := r.RecoveryPoints(b, filter)
		if err != nil {
			return err
		}
		if b.Type == repository.CloudStorage {
			out.Summary = "No historical recovery points. A reported transfer supports previewing a current copy only."
			if len(rows) == 0 {
				out.Summary = "No eligible transfer is recorded for a current copy. Historical generations are unavailable."
			}
			out.Warnings = pointWarnings(b, rows)
			return nil
		}
		out.Before = utc(filter.Before)
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			out.Next = cursor(scope, utc(last.CreatedAt)+"|"+last.JobID)
		}
		out.Points = append(out.Points, rows...)
		out.Warnings = pointWarnings(b, rows)
		out.Summary = fmt.Sprintf("%d candidate jobs on this page, newest first. Tied times are ambiguous and cannot be previewed.", len(rows))
		if len(rows) == 0 {
			out.Warnings = append(out.Warnings, string(noPoint))
		}
		return nil
	})
	return out, err
}

func (t tools) plan(ctx context.Context, in planInput) (preview, error) {
	out := preview{result: result{AsOf: t.now()}, PreviewOnly: true, BackupID: in.BackupID, Source: in.Source, Destination: in.Destination}
	err := t.readBackup(ctx, in.backupInput, requestobjects.Restoring, func(r repository.Inspection, b repository.Backup) error {
		filter, err := in.filter(b, out.AsOf)
		if err != nil {
			return err
		}
		if b.Type == repository.BigQuery {
			if !validID(in.JobID) || in.Prefix != "" {
				return toolError("Pin one BigQuery job UUID and omit prefix.")
			}
			filter.JobID = in.JobID
			out.Before = utc(filter.Before)
		} else if in.JobID != "" {
			return currentOnly
		}
		filter.Limit = 1
		rows, err := r.RecoveryPoints(b, filter)
		if err != nil {
			return err
		}
		if len(rows) != 1 || !validID(rows[0].JobID) || (b.Type == repository.BigQuery && (rows[0].JobID != in.JobID || rows[0].Ambiguous)) {
			return noPoint
		}
		out.Evidence = rows[0]
		out.Warnings = pointWarnings(b, rows)
		out.Region, out.DualRegion = b.Region, b.DualRegion
		out.Checks = []string{
			"Confirm artifact availability, time and retention with the storage provider.",
			"Verify access, locations and an empty isolated destination. Do not overwrite any data.",
		}
		out.Summary = "Read-only preview. No resources created, jobs submitted or data restored."
		if b.Type == repository.CloudStorage {
			return out.storage(b, in.Prefix)
		}
		return out.bigQuery(b)
	})
	return out, err
}

func (p *preview) bigQuery(b repository.Backup) error {
	d := p.Destination
	if d.Bucket != "" || !projectName.MatchString(d.Project) || !datasetName.MatchString(d.Dataset) || !validTable(d.Table) {
		return toolError("Provide only a rehearsal project ID, dataset and new table name.")
	}
	if strings.EqualFold(d.Project, b.SourceProject) && strings.EqualFold(d.Dataset, b.Dataset) {
		return isolate
	}
	if b.UseNativeTableSnapshots {
		dataset := repository.BuildSnapshotDatasetName(b.Dataset, b.ID)
		if strings.EqualFold(d.Project, b.TargetProject) && strings.EqualFold(d.Dataset, dataset) {
			return isolate
		}
		if !projectName.MatchString(b.TargetProject) {
			return noPoint
		}
		p.Method = "restore_native_snapshot"
		p.Artifact = b.TargetProject + "." + dataset + "." + repository.BuildSnapshotTableName(p.Source, p.Evidence.JobID)
	} else {
		if !validBucket(b.Sink) {
			return noPoint
		}
		p.Method = "load_avro"
		p.Artifact = repository.BuildFullObjectStoragePath(b.Sink, b.Dataset, p.Source, p.Evidence.JobID)
	}
	p.Checks = append(p.Checks, "Verify schema, row counts, partition coverage and sample values in isolation before considering any cutover.")
	return nil
}

func (p *preview) storage(b repository.Backup, prefix string) error {
	d := p.Destination
	if d.Project != "" || d.Dataset != "" || d.Table != "" || !validBucket(d.Bucket) {
		return toolError("Provide only a valid rehearsal bucket name.")
	}
	if d.Bucket == b.Bucket || d.Bucket == b.Sink {
		return isolate
	}
	if !validBucket(b.Sink) || b.Sink == b.Bucket {
		return noPoint
	}
	if prefix != "" && (len(prefix) > 1024 || !folder.MatchString(prefix) || strings.Contains("/"+prefix, "/../") ||
		strings.Contains("/"+prefix, "/./") || strings.HasPrefix(prefix, ".trashcan_")) {
		return toolError("Use a relative folder ending in / outside the trashcan.")
	}
	covered := len(b.IncludePath) == 0
	for _, path := range b.IncludePath {
		if path != "" && strings.HasPrefix(prefix, path) {
			covered = true
		}
	}
	if !covered {
		return toolError("Choose a prefix inside the configured include paths.")
	}
	p.Exclude = []string{b.GetTrashcanPath() + "/"}
	for _, path := range b.ExcludePath {
		if strings.HasPrefix(prefix, path) {
			return toolError("This prefix is excluded from the backup.")
		}
		if strings.HasPrefix(path, prefix) {
			p.Exclude = append(p.Exclude, path)
		}
	}
	p.Method = "copy_current_objects"
	p.Artifact = "gs://" + b.Sink + "/" + prefix
	p.Checks = append(p.Checks, "Confirm the latest transfer operation and compare object inventory, checksums and sample contents. Exclude trashcan objects and all excluded prefixes.")
	return nil
}
