// @vitest-environment jsdom
import BackupEditDialog from "@/components/BackupEditDialog.vue";
import { BackupStatus, BackupStrategy, BackupType, DefaultService } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

it.each([7, 0])("saves a native snapshot TTL of %i while preserving its strategy and schedule", async (days) => {
  vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({
    id: "demo",
    type: BackupType.BIG_QUERY,
    strategy: BackupStrategy.SNAPSHOT,
    bigquery_options: { dataset: "sales", use_native_table_snapshots: true },
    snapshot_options: { frequency_in_hours: 24, lifetime_in_days: 7 },
    recovery_point_objective: 24,
    recovery_time_objective: 60,
  });
  const patch = vi
    .spyOn(DefaultService, "patchBackups")
    .mockResolvedValue({ backup_id: "demo", status: BackupStatus.PREPARED });
  const updated = vi.fn();
  const app = createApp(BackupEditDialog, { id: "demo", onUpdated: updated });
  const root = document.createElement("div");
  document.body.append(root);
  try {
    app.mount(root);
    await vi.waitFor(() => expect(document.querySelector("form")).toBeTruthy());
    const field = (label: string) =>
      Array.from(document.querySelectorAll("label")).find((el) => el.textContent?.trim().startsWith(label))!
        .control as HTMLInputElement;
    const header = document.querySelector('[role="dialog"] header')!;
    expect(header.textContent).toContain("Edit sales");
    expect(header.textContent).toContain("Native table snapshots");
    expect(document.querySelector("form")!.textContent).not.toMatch(/Strategy|Use native|Archive after/);
    const submit = document.querySelector<HTMLButtonElement>('button[type="submit"]')!;
    expect(submit.disabled).toBe(true);
    const retention = field("Retention");
    retention.value = String(days);
    retention.dispatchEvent(new Event("input"));
    const description = field("Description");
    description.value = "Updated";
    description.dispatchEvent(new Event("input"));
    await nextTick();
    expect(submit.disabled).toBe(false);
    submit.click();
    await vi.waitFor(() => expect(updated).toHaveBeenCalledOnce());
    expect(patch).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({
        backup_id: "demo",
        description: "Updated",
        snapshot_frequency_in_hours: 24,
        snapshot_ttl: days,
      }),
    );
    expect(patch.mock.calls[0][0]).not.toHaveProperty("strategy");
    expect(patch.mock.calls[0][0]).not.toHaveProperty("bigquery_options");
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
