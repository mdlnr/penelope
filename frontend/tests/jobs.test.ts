// @vitest-environment jsdom
import BackupJobs from "@/components/BackupJobs.vue";
import { DefaultService, JobStatus } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

vi.mock("@/stores", () => ({ useNotificationsStore: () => ({ handleError: vi.fn() }) }));

it("refetches the first job page when a larger page no longer fits in the initial response", async () => {
  const jobs = Array.from({ length: 15 }, (_, index) => ({ id: String(index), status: JobStatus.FINISHED_OK }));
  const load = vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({ jobs });
  const root = document.createElement("div");
  const app = createApp(BackupJobs, { backup: { id: "demo", jobs: jobs.slice(0, 10), jobs_total: jobs.length } });
  try {
    app.mount(root);
    await nextTick();
    expect(load).not.toHaveBeenCalled();
    expect(root.querySelectorAll("tbody tr")).toHaveLength(10);
    const select = root.querySelector("select")!;
    select.value = "25";
    select.dispatchEvent(new Event("change"));
    await vi.waitFor(() => expect(root.querySelectorAll("tbody tr")).toHaveLength(15));
    expect(load).toHaveBeenCalledExactlyOnceWith("demo", 25, 0, undefined);
  } finally {
    app.unmount();
    vi.restoreAllMocks();
  }
});
