import { backupDraft, createPayload, updatePayload, usesNativeSnapshots } from "@/helpers/backupForm";
import { BackupStrategy, BackupType } from "@/models/api";
import { describe, expect, it } from "vitest";

describe("backup form API conversion", () => {
  it.each([0, undefined])("preserves a one-shot snapshot when the stored frequency is %s", (frequency) => {
    const draft = backupDraft({
      type: BackupType.BIG_QUERY,
      strategy: BackupStrategy.SNAPSHOT,
      snapshot_options: { frequency_in_hours: frequency, lifetime_in_days: 4 },
      bigquery_options: { dataset: "analytics", use_native_table_snapshots: true },
      target: { region: "unused" },
    });
    expect(draft.strategy).toBe(BackupStrategy.ONESHOT);
    expect(usesNativeSnapshots(draft)).toBe(true);
    const create = createPayload(draft);
    expect(create.target).toBeUndefined();
    expect(create.strategy).toBe(BackupStrategy.SNAPSHOT);
    expect(create.snapshot_options).toEqual({ frequency_in_hours: 0, lifetime_in_days: 4 });
    const update = updatePayload("demo", draft);
    expect(update.snapshot_frequency_in_hours).toBeUndefined();
    expect(update).not.toHaveProperty("bigquery_options");
    expect(update.snapshot_ttl).toBe(4);
  });

  it("keeps the schedule and path lists editable for recurring Cloud Storage snapshots", () => {
    const draft = backupDraft({
      type: BackupType.CLOUD_STORAGE,
      strategy: BackupStrategy.SNAPSHOT,
      snapshot_options: { frequency_in_hours: 12 },
      gcs_options: { bucket: "archive", include_prefixes: ["events/"], exclude_prefixes: ["logs/"] },
    });
    draft.snapshot_options.frequency_in_hours = 24;
    expect(updatePayload("demo", draft)).toMatchObject({
      backup_id: "demo",
      snapshot_frequency_in_hours: 24,
      include_path: ["events/"],
      exclude_path: ["logs/"],
    });
  });

  it("ignores hidden options when the user changes strategy or source type", () => {
    const draft = backupDraft({
      type: BackupType.BIG_QUERY,
      strategy: BackupStrategy.SNAPSHOT,
      snapshot_options: { frequency_in_hours: 6 },
      bigquery_options: { dataset: "events", use_native_table_snapshots: true },
      target: { region: "eu" },
    });
    draft.strategy = BackupStrategy.MIRROR;
    draft.mirror_options.lifetime_in_days = 7;
    const mirror = createPayload(draft);
    expect(mirror.target?.region).toBe("eu");
    expect(mirror.bigquery_options?.use_native_table_snapshots).toBe(false);
    expect(mirror.snapshot_options).toBeUndefined();
    expect(mirror.mirror_options?.lifetime_in_days).toBe(7);
    draft.type = BackupType.CLOUD_STORAGE;
    draft.gcs_options.bucket = "logs";
    expect(createPayload(draft).bigquery_options).toBeUndefined();
    expect(createPayload(draft).gcs_options?.bucket).toBe("logs");
  });
});
