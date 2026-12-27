// @vitest-environment jsdom
import BackupJobs from "@/components/BackupJobs.vue";
import { formatBackupTime } from "@/helpers/backups";
import { createMockFetch } from "@/mocks/api";
import { DefaultService, JobStatus } from "@/models/api";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

const root = document.createElement("div");
let app: App;
const request = vi.fn<typeof fetch>();
const rows = () => root.querySelectorAll<HTMLButtonElement>("tbody .source-toggle");
const details = () => root.querySelector(".ui-row-details");
const summary = () => root.querySelector(".job-results [role=status]")?.textContent?.replace(/\s+/g, " ").trim();
const button = (name: string) =>
  Array.from(root.querySelectorAll("button")).find(
    (element) => element.getAttribute("aria-label") === name || element.textContent?.trim() === name,
  )!;
const unavailable = () => Response.json({ error: { code: 503, message: "Temporarily unavailable" } }, { status: 503 });

async function start(scenario?: string) {
  request.mockReset().mockImplementation(createMockFetch({ scenario }));
  vi.stubGlobal("fetch", request);
  const backup = await DefaultService.getSingleBackup("demo-1");
  request.mockClear();
  app = createApp(BackupJobs, { backup });
  document.body.append(root);
  app.mount(root);
  await nextTick();
  return backup;
}

afterEach(() => {
  app.unmount();
  root.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function search(term: string) {
  const input = root.querySelector<HTMLInputElement>('input[type="search"]')!;
  input.value = term;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await nextTick();
}

async function filter(label: string) {
  const select = root.querySelector<HTMLSelectElement>(".job-tools select")!;
  select.value = Array.from(select.options).find((option) => option.text === label)!.value;
  select.dispatchEvent(new Event("change", { bubbles: true }));
  await nextTick();
}

it("combines failure filters with text on the embedded history and resets the table", async () => {
  await start();
  expect(rows()).toHaveLength(10);
  expect(root.textContent).toContain("1–10 of 16");
  await filter("All failures");
  expect(rows()).toHaveLength(3);
  expect(root.textContent).toContain("3 matches");
  expect(root.querySelector("tbody")?.textContent).toContain("Quota exceeded");
  await search("  Completed_ORDERS ");
  expect(rows()).toHaveLength(2);
  rows()[0].click();
  await nextTick();
  expect(details()?.textContent).toContain("demo-1-job-2");
  expect(button("Get recovery commands")).toBeUndefined();
  await search("unrelated");
  expect(details()).toBeNull();
  expect(root.textContent).toContain("No matching jobs");
  button("Clear filters").click();
  await nextTick();
  expect(rows()).toHaveLength(10);
  await filter("Deleted");
  rows()[0].click();
  await nextTick();
  expect(details()?.textContent).toContain("Deleted");
  expect(button("Get recovery commands")).toBeUndefined();
  expect(request).not.toHaveBeenCalled();
});

it("finds long cloud IDs and shows complete, copyable identifiers and local times", async () => {
  const backup = await start();
  const job = backup.jobs![4];
  const writeText = vi.fn().mockResolvedValueOnce(undefined).mockRejectedValueOnce(new Error("denied"));
  vi.stubGlobal("navigator", { clipboard: { writeText } });
  await search("EUROPE-WEST3 open_orders");
  expect(rows()).toHaveLength(1);
  rows()[0].click();
  await nextTick();
  expect(rows()[0].getAttribute("aria-expanded")).toBe("true");
  expect(details()?.querySelector("td")?.colSpan).toBe(4);
  expect(details()?.textContent).toContain(job.foreign_job_id);
  expect(details()?.textContent).toContain(formatBackupTime(job.created));
  expect(details()?.textContent).toContain(formatBackupTime(job.updated));
  expect(details()?.textContent).toContain(Intl.DateTimeFormat().resolvedOptions().timeZone);
  expect(button("Get recovery commands")).toBeTruthy();
  button("Copy Google Cloud job ID " + job.foreign_job_id).click();
  await vi.waitFor(() => expect(root.querySelector(".compact [role=status]")?.textContent).toBe("Copied"));
  expect(writeText).toHaveBeenLastCalledWith(job.foreign_job_id);
  button("Copy job ID " + job.id).click();
  await vi.waitFor(() => expect(details()?.textContent).toContain("Copy manually"));
  expect(writeText).toHaveBeenLastCalledWith(job.id);
  await search(job.created!.split("T")[0]);
  expect(details()).toBeNull();
  expect(root.textContent).toContain(job.foreign_job_id);
  expect(request).not.toHaveBeenCalled();
});

it("searches older batches on demand, retaining results and retrying the same batch after a failure", async () => {
  const backup = await start("large");
  expect(backup.jobs_total).toBe(240);
  const load = vi.spyOn(DefaultService, "getSingleBackup");
  await search("completed_orders");
  expect(summary()).toBe("50 matches · 100 jobs checked");
  expect(load).not.toHaveBeenCalled();
  rows()[0].click();
  await nextTick();
  expect(details()?.textContent).toContain("demo-1-job-2");
  request.mockResolvedValueOnce(unavailable());
  button("Search older jobs").click();
  await vi.waitFor(() => expect(root.querySelector("[role=alert]")?.textContent).toContain("Temporarily unavailable"));
  expect(root.textContent).toContain("1–10 of 50");
  button("Try again").click();
  await vi.waitFor(() => expect(summary()).toBe("100 matches · 200 jobs checked"));
  expect(details()?.textContent).toContain("demo-1-job-2");
  await search("demo-1-job-224");
  expect(summary()).toBe("0 matches · 200 jobs checked");
  button("Search older jobs").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(1));
  expect(rows()[0].getAttribute("aria-label")).toContain("demo-1-job-224");
  expect(button("Search older jobs")).toBeUndefined();
  expect(load.mock.calls).toEqual([
    ["demo-1", 100, 1, undefined],
    ["demo-1", 100, 1, undefined],
    ["demo-1", 100, 2, undefined],
  ]);
  button("Clear").click();
  await nextTick();
  expect(root.textContent).toContain("1–10 of 240");
  expect(load).toHaveBeenCalledTimes(3);
});

it("filters large histories on the server and cancels superseded requests", async () => {
  await start("large");
  const load = vi.spyOn(DefaultService, "getSingleBackup");
  const pending = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(pending.promise);
  await filter("Succeeded");
  await vi.waitFor(() => expect(request).toHaveBeenCalledOnce());
  const cancel = vi.spyOn(load.mock.results[0].value, "cancel");
  await filter("All failures");
  expect(cancel).toHaveBeenCalledOnce();
  pending.resolve(Response.json({ jobs: [] }));
  await vi.waitFor(() => expect(rows()).toHaveLength(10));
  expect(load).toHaveBeenNthCalledWith(1, "demo-1", 100, 0, JobStatus.FINISHED_OK);
  expect(load).toHaveBeenNthCalledWith(2, "demo-1", 100, 0, "Error,FinishedError,FinishedQuotaError");
  expect(root.querySelector("tbody")?.textContent).not.toContain("Succeeded");
  expect(button("Search older jobs")).toBeUndefined();
  await search("quota");
  expect(rows()).toHaveLength(1);
  expect(load).toHaveBeenCalledTimes(2);
  button("Clear").click();
  await nextTick();
  expect(root.textContent).toContain("1–10 of 240");
  expect(root.querySelector("tbody")?.textContent).toContain("Pending");
});

it("refreshes the current page and recovers from a page load failure", async () => {
  await start("large");
  const load = vi.spyOn(DefaultService, "getSingleBackup");
  request.mockResolvedValueOnce(unavailable());
  button("Next page").click();
  await vi.waitFor(() => expect(root.textContent).toContain("Unable to load jobs"));
  button("Try again").click();
  await vi.waitFor(() => expect(rows()[0]?.getAttribute("aria-label")).toContain("demo-1-job-11"));
  rows()[0].click();
  await nextTick();
  expect(details()).toBeTruthy();
  button("Refresh jobs").click();
  await vi.waitFor(() => expect(details()).toBeNull());
  expect(root.textContent).toContain("11–20 of 240");
  expect(load.mock.calls).toEqual(Array(3).fill(["demo-1", 10, 1, undefined]));
  button("Previous page").click();
  await vi.waitFor(() => expect(rows()[0]?.getAttribute("aria-label")).toContain("demo-1-job-1"));
  expect(load).toHaveBeenLastCalledWith("demo-1", 10, 0, undefined);
});
