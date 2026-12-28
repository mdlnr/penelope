// @vitest-environment jsdom
import BackupRecovery from "@/components/BackupRecovery.vue";
import { BackupType, DefaultService, type Job, JobStatus } from "@/models/api";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

let app: App;
const root = document.createElement("div");
const button = (text: string) =>
  Array.from(root.querySelectorAll("button")).find(
    (item) => item.textContent?.trim() === text || item.getAttribute("aria-label") === text,
  )!;
function start(initialJob?: Job) {
  document.body.append(root);
  app = createApp(BackupRecovery, {
    backup: { id: "demo", type: BackupType.BIG_QUERY, recoverable_jobs_total: 11 },
    initialJob,
  });
  app.mount(root);
}
afterEach(() => {
  app.unmount();
  root.remove();
  vi.restoreAllMocks();
});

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
    .mockResolvedValueOnce({ warning: "Incomplete recovery.", actions: [{ action: 'restore "dataset"' }] })
    .mockResolvedValue({ actions: [{ action: 'restore "dataset"' }] });
  start();
  await vi.waitFor(() => expect(root.querySelector("tbody button")).toBeTruthy());
  expect(jobs).toHaveBeenNthCalledWith(1, "demo", 10, 0, JobStatus.FINISHED_OK);
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  await vi.waitFor(() => expect(root.querySelector("tbody button")).toBeTruthy());
  expect(jobs).toHaveBeenNthCalledWith(2, "demo", 10, 1, JobStatus.FINISHED_OK);
  root.querySelector<HTMLButtonElement>("tbody button")!.click();
  await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toContain("dataset"));
  expect(document.activeElement).toBe(root.querySelector("textarea"));
  expect(root.querySelector('[role="alert"]')?.textContent).toBe("Incomplete recovery.");
  expect(restore).toHaveBeenCalledExactlyOnceWith("demo", "older");
  button("Back to recovery points").click();
  await vi.waitFor(() => expect(document.activeElement).toBe(button("Preview commands for job older")));
  expect(button("Preview commands for job older").getAttribute("aria-current")).toBe("true");
  expect(root.textContent).toContain("11–11 of 11");
  expect(jobs).toHaveBeenCalledTimes(2);
  button("Preview latest").click();
  await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toContain("dataset"));
  expect(root.textContent).not.toContain("Incomplete recovery.");
  expect(restore).toHaveBeenLastCalledWith("demo", undefined);
  expect(root.querySelector(".command-view")?.textContent).toContain("Latest backup");
});

it("keeps the selected recovery point for retries and disables copying until commands arrive", async () => {
  const jobs = vi.spyOn(DefaultService, "getSingleBackup");
  const restore = vi
    .spyOn(DefaultService, "getRestore")
    .mockRejectedValueOnce(new Error("network"))
    .mockResolvedValueOnce({ actions: [{ action: "restored command" }] });
  start({ id: "chosen", status: JobStatus.FINISHED_OK, source: "orders" });
  await vi.waitFor(() => expect(button("Try again")).toBeTruthy());
  expect(button("Copy commands").disabled).toBe(true);
  expect(root.textContent).toContain("Could not generate recovery commands");
  button("Try again").click();
  await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toBe("restored command"));
  expect(restore.mock.calls).toEqual([
    ["demo", "chosen"],
    ["demo", "chosen"],
  ]);
  expect(button("Copy commands").disabled).toBe(false);
  expect(jobs).not.toHaveBeenCalled();
});

it("rejects foreign, deleted, failed and unidentified jobs even when the response contains them", async () => {
  const success = { id: "ok", status: JobStatus.FINISHED_OK };
  const foreign = { ...success, id: "wrong", backup_id: "elsewhere" };
  const restore = vi.spyOn(DefaultService, "getRestore");
  vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({
    jobs: [
      foreign,
      { ...success, id: "gone", deleted: "2026-01-01" },
      { ...success, id: undefined },
      { id: "failed", status: JobStatus.ERROR },
      success,
    ],
    recoverable_jobs_total: 1,
  });
  start(foreign);
  await vi.waitFor(() => expect(button("Preview commands for job ok")).toBeTruthy());
  expect(root.querySelectorAll("tbody button")).toHaveLength(1);
  expect(restore).not.toHaveBeenCalled();
});

it("uses the successful status on recovery searches and discards late command responses after going back", async () => {
  const jobs = vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({
    jobs: [{ id: "old", status: JobStatus.FINISHED_OK, source: "warehouse" }],
    recoverable_jobs_total: 1,
  });
  const pending = Promise.withResolvers<{ actions: { action: string }[] }>();
  const restore = vi
    .spyOn(DefaultService, "getRestore")
    .mockImplementation(() => pending.promise as ReturnType<typeof DefaultService.getRestore>);
  start();
  await vi.waitFor(() => expect(button("Preview commands for job old")).toBeTruthy());
  const search = root.querySelector<HTMLInputElement>("input[type=search]")!;
  search.value = "warehouse";
  search.dispatchEvent(new Event("input", { bubbles: true }));
  await vi.waitFor(() => expect(jobs).toHaveBeenLastCalledWith("demo", 100, 0, JobStatus.FINISHED_OK));
  button("Preview commands for job old").click();
  await nextTick();
  expect(restore).toHaveBeenCalledExactlyOnceWith("demo", "old");
  button("Back to recovery points").click();
  await nextTick();
  pending.resolve({ actions: [{ action: "late" }] });
  await pending.promise;
  await nextTick();
  expect(root.querySelector("textarea")).toBeNull();
  expect(search.value).toBe("warehouse");
  expect(document.activeElement).toBe(button("Preview commands for job old"));
});

it("filters by local creation date across midnight and retains the latest point while searching", async () => {
  const local = (day: number, hour: number) => new Date(2026, 1, day, hour, 30).toISOString();
  const success = { status: JobStatus.FINISHED_OK };
  const jobs = [
    { ...success, id: "new", source: "orders", created: local(3, 0) },
    { ...success, id: "old", source: "orders", created: local(2, 23), updated: local(3, 1) },
    { ...success, id: "other", source: "invoices", created: local(2, 21) },
    { ...success, id: "undated", source: "orders", updated: local(2, 23) },
  ];
  const load = vi.spyOn(DefaultService, "getSingleBackup").mockResolvedValue({ jobs, recoverable_jobs_total: 4 });
  const restore = vi.spyOn(DefaultService, "getRestore").mockResolvedValue({ actions: [{ action: "restore" }] });
  start();
  await vi.waitFor(() => expect(button("Preview commands for job new")).toBeTruthy());
  const latest = () => root.querySelector(".recovery-intro time")?.getAttribute("datetime");
  expect(latest()).toBe(local(3, 0));
  const date = root.querySelector<HTMLInputElement>("input[type=date]")!;
  date.value = "2026-02-02";
  date.dispatchEvent(new Event("input", { bubbles: true }));
  await vi.waitFor(() => expect(root.querySelectorAll("tbody button")).toHaveLength(2));
  expect(load).toHaveBeenLastCalledWith("demo", 100, 0, JobStatus.FINISHED_OK);
  expect(button("Preview commands for job new")).toBeUndefined();
  expect(button("Preview commands for job undated")).toBeUndefined();
  const search = root.querySelector<HTMLInputElement>("input[type=search]")!;
  search.value = "ORDERS";
  search.dispatchEvent(new Event("input", { bubbles: true }));
  await nextTick();
  expect(root.querySelectorAll("tbody button")).toHaveLength(1);
  expect(latest()).toBe(local(3, 0));
  expect(load).toHaveBeenCalledTimes(2);
  button("Preview commands for job old").click();
  await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toBe("restore"));
  expect(restore).toHaveBeenCalledExactlyOnceWith("demo", "old");
  button("Back to recovery points").click();
  await nextTick();
  expect(date.value).toBe("2026-02-02");
  expect(search.value).toBe("ORDERS");
  button("Clear").click();
  await vi.waitFor(() => expect(root.querySelectorAll("tbody button")).toHaveLength(4));
  expect(date.value).toBe("");
  expect(document.activeElement).toBe(search);
});

it("keeps a mismatched or empty response out of the preview and allows a clean retry", async () => {
  const restore = vi
    .spyOn(DefaultService, "getRestore")
    .mockResolvedValueOnce({ backup_id: "other", actions: [{ action: "unrelated command" }] })
    .mockResolvedValueOnce({ backup_id: "demo", actions: [{}, { action: "  " }] })
    .mockResolvedValueOnce({ backup_id: "demo", actions: [{}, { action: "right command" }] });
  start({ id: "chosen", status: JobStatus.FINISHED_OK });
  await vi.waitFor(() => expect(root.textContent).toContain("different backup"));
  expect(root.querySelector("textarea")).toBeNull();
  expect(button("Download .txt").disabled).toBe(true);
  expect(document.activeElement).toBe(button("Try again"));
  button("Try again").click();
  await vi.waitFor(() => expect(root.textContent).toContain("No commands are available"));
  expect(button("Copy commands").disabled).toBe(true);
  button("Try again").click();
  await vi.waitFor(() => expect(root.querySelector("textarea")?.value).toBe("right command"));
  expect(restore.mock.calls).toEqual(Array(3).fill(["demo", "chosen"]));
});

it("expands the preview and switches platform without losing the job or making another request", async () => {
  const restore = vi
    .spyOn(DefaultService, "getRestore")
    .mockResolvedValue({ actions: [{ action: 'first "main_table"' }, { action: 'second "other_table"' }] });
  start({ id: "chosen", created: "2026-03-01T04:35:12Z", status: JobStatus.FINISHED_OK, source: "main_table" });
  await vi.waitFor(() => expect(root.querySelector("textarea")).toBeTruthy());
  const area = root.querySelector("textarea")!;
  const choose = (platform: string) => root.querySelector<HTMLInputElement>('input[value="' + platform + '"]')!.click();
  choose("unix");
  await nextTick();
  expect(area.value).toBe("first 'main_table'\n\nsecond 'other_table'");
  expect(area.readOnly).toBe(true);
  expect(area.selectionStart).toBe(0);
  expect(root.querySelector(".count")?.textContent).toBe("2");
  button("Expand preview").click();
  await nextTick();
  expect(button("Collapse preview").getAttribute("aria-expanded")).toBe("true");
  expect(root.querySelector(".compact-summary")).toBeTruthy();
  choose("windows");
  await nextTick();
  expect(area.value).toBe('first "main_table"\n\nsecond "other_table"');
  button("Collapse preview").click();
  await nextTick();
  expect(root.querySelector(".recovery-summary")?.textContent).toContain("chosen");
  expect(restore).toHaveBeenCalledExactlyOnceWith("demo", "chosen");
});
