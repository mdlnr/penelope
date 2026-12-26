// @vitest-environment jsdom
import BackupEditDialog from "@/components/BackupEditDialog.vue";
import { BackupStrategy, BackupType, DefaultService } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

vi.mock("@/stores", () => ({ useNotificationsStore: () => ({ addNotification: vi.fn(), handleError: vi.fn() }) }));

it("updates the selected backup without changing its strategy or native snapshot settings", async () => {
  vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({
    id: "demo",
    type: BackupType.BIG_QUERY,
    strategy: BackupStrategy.SNAPSHOT,
    bigquery_options: { dataset: "sales", use_native_table_snapshots: true },
    snapshot_options: { frequency_in_hours: 24, lifetime_in_days: 7 },
    recovery_point_objective: 24,
    recovery_time_objective: 60,
  });
  const patch = vi.spyOn(DefaultService, "patchBackups").mockResolvedValue({});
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
    expect(field("Use native").disabled).toBe(true);
    expect(field("Strategy").readOnly).toBe(true);
    const description = field("Description");
    description.value = "Updated";
    description.dispatchEvent(new Event("input"));
    await nextTick();
    document.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await vi.waitFor(() => expect(updated).toHaveBeenCalledOnce());
    expect(patch).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({
        backup_id: "demo",
        description: "Updated",
        snapshot_frequency_in_hours: 24,
        snapshot_ttl: 7,
      }),
    );
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
