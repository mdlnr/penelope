// @vitest-environment jsdom
import { BackupStatus, BackupType, DefaultService } from "@/models/api";
import Home from "@/pages/Home.vue";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

vi.mock("@/stores", () => ({ useNotificationsStore: () => ({ addNotification: vi.fn(), handleError: vi.fn() }) }));
vi.mock("@/components/BackupCreateDialog.vue", () => ({ default: { render: () => null } }));
vi.mock("@/components/BackupEditDialog.vue", () => ({ default: { render: () => null } }));
vi.mock("@/components/BackupViewDialog.vue", () => ({ default: { render: () => null } }));

it("clears hidden selections and requires confirmation before deleting backups", async () => {
  const running = {
    id: "1",
    status: BackupStatus.RUNNING,
    type: BackupType.BIG_QUERY,
    bigquery_options: { dataset: "events", table: ["clicks"] },
  };
  const paused = {
    id: "2",
    status: BackupStatus.PAUSED,
    type: BackupType.CLOUD_STORAGE,
    gcs_options: { bucket: "archive" },
  };
  const list = vi.spyOn(DefaultService, "getBackups").mockResolvedValue({ backups: [running, paused] });
  const patch = vi.spyOn(DefaultService, "patchBackups").mockResolvedValue({});
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(Home);
  const button = (text: string, parent: ParentNode = root) =>
    Array.from(parent.querySelectorAll("button")).find((el) => el.textContent?.trim() === text)!;
  const checkbox = () => root.querySelector<HTMLInputElement>('tbody input[type="checkbox"]')!;
  try {
    app.mount(root);
    await vi.waitFor(() => expect(root.querySelectorAll("tbody tr")).toHaveLength(2));
    checkbox().click();
    await nextTick();
    expect(button("Resume").disabled).toBe(true);
    expect(button("Pause").disabled).toBe(false);
    const search = root.querySelector<HTMLInputElement>('input[type="search"]')!;
    search.value = "clicks";
    search.dispatchEvent(new Event("input"));
    await nextTick();
    expect(root.querySelectorAll("tbody tr")).toHaveLength(1);
    expect(checkbox().checked).toBe(false);
    checkbox().click();
    await nextTick();
    button("Delete").click();
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"]')).toBeTruthy());
    expect(patch).not.toHaveBeenCalled();
    button("Delete", document.querySelector('[role="dialog"]')!).click();
    await vi.waitFor(() => expect(list).toHaveBeenCalledTimes(2));
    expect(patch).toHaveBeenCalledExactlyOnceWith({ backup_id: "1", status: BackupStatus.TO_DELETE });
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
