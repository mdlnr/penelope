// @vitest-environment jsdom
import BackupRecovery from "@/components/BackupRecovery.vue";
import { BackupType, DefaultService, JobStatus } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

vi.mock("@/stores", () => ({ useNotificationsStore: () => ({ addNotification: vi.fn(), handleError: vi.fn() }) }));

it("requests successful jobs for each page and generates commands for the selected job", async () => {
  const jobs = vi
    .spyOn(DefaultService, "getSingleBackup")
    .mockResolvedValueOnce({
      jobs: [{ id: "latest", status: JobStatus.FINISHED_OK }],
    })
    .mockResolvedValueOnce({
      jobs: [{ id: "older", status: JobStatus.FINISHED_OK }],
    });
  const restore = vi
    .spyOn(DefaultService, "getRestore")
    .mockResolvedValue({ actions: [{ action: 'restore "dataset"' }] });
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(BackupRecovery, {
    backup: { id: "demo", type: BackupType.BIG_QUERY, recoverable_jobs_total: 11 },
  });
  try {
    app.mount(root);
    await vi.waitFor(() => expect(root.querySelector("tbody button")).toBeTruthy());
    expect(jobs).toHaveBeenNthCalledWith(1, "demo", 10, 0, JobStatus.FINISHED_OK);
    root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
    await nextTick();
    await vi.waitFor(() => expect(root.querySelector("tbody button")).toBeTruthy());
    expect(jobs).toHaveBeenNthCalledWith(2, "demo", 10, 1, JobStatus.FINISHED_OK);
    root.querySelector<HTMLButtonElement>("tbody button")!.click();
    await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toContain("dataset"));
    expect(restore).toHaveBeenCalledExactlyOnceWith("demo", "older");
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
