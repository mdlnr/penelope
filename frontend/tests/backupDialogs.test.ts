// @vitest-environment jsdom
import BackupTable from "@/components/BackupTable.vue";
import { createMockFetch } from "@/mocks/api";
import { DefaultService } from "@/models/api";
import { usePrincipalStore } from "@/stores";
import { createPinia } from "pinia";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

vi.mock("vue-echarts", () => ({ default: { render: () => null } }));

let app: App;
const root = document.createElement("div");
const updated = vi.fn();
const request = vi.fn<typeof fetch>();
const failure = () => Response.json({ error: { code: 503, message: "Temporarily unavailable" } }, { status: 503 });

beforeEach(async () => {
  request.mockReset().mockImplementation(createMockFetch());
  vi.stubGlobal("fetch", request);
  const { backups } = await DefaultService.getBackups();
  app = createApp(BackupTable, { rows: backups, loading: false, modelValue: [], onUpdated: updated });
  document.body.append(root);
  const pinia = createPinia();
  await usePrincipalStore(pinia).principal.initPrincipal();
  app.use(pinia).mount(root);
});

afterEach(() => {
  app.unmount();
  root.remove();
  updated.mockClear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
const button = (text: string) =>
  Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (element) => element.textContent?.trim() === text,
  )!;
const field = (name: string) =>
  Array.from(document.querySelectorAll("label")).find((label) => label.textContent?.trim().startsWith(name))!
    .control as HTMLInputElement;
const open = (label: string) => root.querySelector<HTMLButtonElement>(`[aria-label="${label}"]`)!.click();

async function enter(label: string, value: string) {
  const input = field(label);
  input.value = value;
  input.dispatchEvent(new Event("input", { bubbles: true }));
  await nextTick();
  return input;
}

it("retries a failed load and save without losing the draft, then shows the saved backup", async () => {
  request.mockResolvedValueOnce(failure());
  open("View details for orders");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Temporarily unavailable"));
  button("Try again").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Every 24 h"));
  expect(dialog()?.textContent).toContain("30 days");
  button("Edit backup").click();
  await vi.waitFor(() => expect(field("Description").value).toBe("Sample backup for orders"));
  await enter("Description", "Fulfillment exports");
  await enter("Interval", "12");
  request.mockResolvedValueOnce(failure());
  button("Save changes").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Could not save. Temporarily unavailable"));
  expect(field("Description").value).toBe("Fulfillment exports");
  expect(updated).not.toHaveBeenCalled();
  button("Retry save").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Every 12 h"));
  expect(dialog()?.textContent).toContain("Fulfillment exports");
  expect(dialog()?.textContent).toContain("Backup updated");
  expect(updated).toHaveBeenCalledOnce();
  button("Close").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
});

it("validates table conflicts, recognizes undo, and only discards changes after confirmation", async () => {
  const patch = vi.spyOn(DefaultService, "patchBackups");
  open("Edit backup orders");
  await vi.waitFor(() => expect(button("Save changes").disabled).toBe(true));
  await vi.waitFor(() => expect(field("Exclude tables")).toBeTruthy());
  const exclude = await enter("Exclude tables", "open_orders");
  expect(button("Save changes").disabled).toBe(false);
  exclude.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", cancelable: true, bubbles: true }));
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("open_orders is also included"));
  expect(button("Save changes").disabled).toBe(true);
  dialog()!.querySelector<HTMLButtonElement>('[aria-label="Clear Exclude tables"]')!.click();
  await vi.waitFor(() => expect(dialog()?.textContent).not.toContain("Unsaved changes"));
  expect(button("Save changes").disabled).toBe(true);
  const description = await enter("Description", "Keep this draft");
  description.focus();
  description.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", cancelable: true, bubbles: true }));
  await vi.waitFor(() => expect(button("Keep editing")).toBeTruthy());
  button("Keep editing").click();
  await vi.waitFor(() => expect(document.activeElement).toBe(description));
  expect(description.value).toBe("Keep this draft");
  button("Cancel").click();
  await vi.waitFor(() => expect(button("Discard changes")).toBeTruthy());
  button("Discard changes").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(patch).not.toHaveBeenCalled();
});

it("loads estimates on demand and retries a failed estimate without repeating compliance checks", async () => {
  request.mockImplementation(createMockFetch({ scenario: "cost-error" }));
  const costs = vi.spyOn(DefaultService, "postBackupsCalculate");
  const checks = vi.spyOn(DefaultService, "postBackupsCompliance");
  open("View details for orders");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Source"));
  expect(costs).not.toHaveBeenCalled();
  expect(checks).not.toHaveBeenCalled();
  button("Costs & checks").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample schedule check"));
  expect(dialog()?.textContent).toContain("Could not estimate backup costs");
  expect(dialog()?.textContent).toContain("Simulated billing outage.");
  button("Retry estimate").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("€207.30"));
  expect(dialog()?.querySelector(".facts")?.textContent).toContain("30 days");
  expect(dialog()?.textContent).not.toContain("Month 30");
  expect(costs).toHaveBeenCalledTimes(2);
  expect(checks).toHaveBeenCalledOnce();
});

it("shares an in-flight refresh across tab changes and cancels both requests when the dialog closes", async () => {
  const costs = vi.spyOn(DefaultService, "postBackupsCalculate");
  const checks = vi.spyOn(DefaultService, "postBackupsCompliance");
  open("View details for orders");
  await vi.waitFor(() => expect(button("Costs & checks")).toBeTruthy());
  button("Costs & checks").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("€207.30"));
  const estimate = Promise.withResolvers<Response>();
  const compliance = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(estimate.promise).mockReturnValueOnce(compliance.promise);
  const refresh = () => dialog()!.querySelector<HTMLButtonElement>('[aria-label="Refresh costs and checks"]')!;
  refresh().click();
  await vi.waitFor(() => expect(refresh().disabled).toBe(true));
  refresh().click();
  button("Details").focus();
  await vi.waitFor(() => expect(button("Details").getAttribute("aria-selected")).toBe("true"));
  button("Costs & checks").focus();
  await vi.waitFor(() => expect(button("Costs & checks").getAttribute("aria-selected")).toBe("true"));
  expect(costs).toHaveBeenCalledTimes(2);
  expect(checks).toHaveBeenCalledTimes(2);
  const responses = [costs.mock.results[1].value, checks.mock.results[1].value];
  expect(responses.every((response) => !response.isCancelled)).toBe(true);
  button("Close").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(responses.every((response) => response.isCancelled)).toBe(true);
  estimate.resolve(Response.json({ costs: [] }));
  compliance.resolve(Response.json({ checks: [] }));
});

it("opens recovery for the expanded job and keeps the filtered history intact on return", async () => {
  const restore = vi.spyOn(DefaultService, "getRestore");
  const load = vi.spyOn(DefaultService, "getSingleBackup");
  open("View details for orders");
  await vi.waitFor(() => expect(button("Jobs")).toBeTruthy());
  expect(dialog()?.querySelector(".job-list")).toBeNull();
  button("Jobs").focus();
  await vi.waitFor(() => expect(dialog()?.querySelector(".job-list")).toBeTruthy());
  await enter("Search jobs", "demo-1-job");
  dialog()!.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  const show = dialog()!.querySelector<HTMLButtonElement>('[aria-label$="· demo-1-job-14"]')!;
  show.click();
  await nextTick();
  const created = dialog()!.querySelector(".job-details dl + dl dd")!.textContent;
  expect(restore).not.toHaveBeenCalled();
  button("Get recovery commands").click();
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toContain("through demo-1-job-14"));
  expect(restore).toHaveBeenCalledExactlyOnceWith("demo-1", "demo-1-job-14");
  expect(dialog()?.querySelector(".command-view")?.textContent).toContain(created);
  expect(dialog()?.querySelector(".command-view")?.textContent).toContain("completed_orders");
  expect(document.activeElement).toBe(dialog()?.querySelector("textarea"));
  expect(load).toHaveBeenCalledOnce();
  button("Jobs").focus();
  await vi.waitFor(() =>
    expect(dialog()?.querySelector(".command-view")?.closest("[role=tabpanel]")?.hasAttribute("hidden")).toBe(true),
  );
  expect(field("Search jobs").value).toBe("demo-1-job");
  expect(dialog()?.textContent).toContain("11–16 of 16");
  expect(show.getAttribute("aria-expanded")).toBe("true");
  expect(show.isConnected).toBe(true);
  expect(load).toHaveBeenCalledOnce();
  button("Recovery").focus();
  await vi.waitFor(() =>
    expect(dialog()?.querySelector("[role=tabpanel]:not([hidden]) textarea")?.textContent).toBeDefined(),
  );
  expect(dialog()?.querySelector("textarea")?.value).toContain("through demo-1-job-14");
  expect(restore).toHaveBeenCalledOnce();
  button("Jobs").focus();
  await vi.waitFor(() => expect(button("Jobs").getAttribute("aria-selected")).toBe("true"));
  dialog()!.querySelector<HTMLButtonElement>('[aria-label$="· demo-1-job-15"]')!.click();
  await nextTick();
  button("Get recovery commands").click();
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toContain("through demo-1-job-15"));
  expect(restore).toHaveBeenLastCalledWith("demo-1", "demo-1-job-15");
});

it("shows a mirror's paths and saves retention without a snapshot interval", async () => {
  const patch = vi.spyOn(DefaultService, "patchBackups");
  open("Edit backup media-archive");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Include paths"));
  expect(dialog()?.textContent).not.toContain("Interval (hours)");
  await enter("Retention", "14");
  const paths = await enter("Include paths", "images/");
  paths.focus();
  button("Save changes").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(patch).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({ include_path: ["images/"], mirror_ttl: 14, snapshot_frequency_in_hours: undefined }),
  );
  open("View details for media-archive");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("images/"));
  expect(dialog()?.textContent).toContain("Hourly");
  expect(dialog()?.textContent).toContain("14 days");
});

it("protects a pending filter on Escape before the user presses Enter", async () => {
  open("Edit backup media-archive");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Include paths"));
  const input = await enter("Include paths", "logs/");
  input.focus();
  input.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", cancelable: true, bubbles: true }));
  await vi.waitFor(() => expect(button("Keep editing")).toBeTruthy());
  button("Keep editing").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("logs/"));
  expect(button("Save changes").disabled).toBe(false);
});

it("keeps the editor open and prevents another submission while saving", async () => {
  open("Edit backup orders");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Include tables"));
  await enter("Description", "Scheduled exports");
  const pending = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(pending.promise);
  const patch = vi.spyOn(DefaultService, "patchBackups");
  button("Save changes").click();
  await vi.waitFor(() => expect(button("Saving…").disabled).toBe(true));
  expect(button("Cancel").disabled).toBe(true);
  dialog()!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", cancelable: true, bubbles: true }));
  await nextTick();
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
  button("Saving…").click();
  expect(patch).toHaveBeenCalledOnce();
  pending.resolve(Response.json({}));
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(updated).toHaveBeenCalledOnce();
});

it("shows the native snapshot destination and warns when existing data could expire", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  open("View details for inventory");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Native table snapshots"));
  expect(dialog()?.textContent).toContain("All tables");
  expect(dialog()?.textContent).not.toContain("Clean up trashcan");
  expect(dialog()?.querySelector('a[href*="p=demo-recovery"]')?.textContent).toContain("bkp_inventory_demo_3");
  button("Costs & checks").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample schedule check"));
  expect(dialog()?.textContent).toContain("does not cover native BigQuery snapshots");
  expect(calculate).not.toHaveBeenCalled();
  button("Edit backup").click();
  await vi.waitFor(() => expect(field("Retention").value).toBe("30"));
  expect((await enter("Retention", "0")).validity.valid).toBe(true);
  expect(dialog()?.textContent).not.toContain("expire immediately");
  await enter("Retention", "14");
  expect(dialog()?.textContent).toContain("Older snapshots may expire immediately");
  await enter("Retention", "45");
  expect(dialog()?.textContent).not.toContain("expire immediately");
});

it("keeps a finished one-time backup distinct from scheduled snapshots", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  open("View details for sales");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("One-time snapshot"));
  expect(dialog()?.textContent).toContain("Once");
  button("Costs & checks").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("unavailable for finished backups"));
  expect(calculate).not.toHaveBeenCalled();
  button("Edit backup").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Retention (days)"));
  expect(dialog()?.textContent).not.toContain("Interval (hours)");
});

it("confirms trashcan cleanup, supports retry, and prevents duplicate scheduling", async () => {
  const cleanup = vi.spyOn(DefaultService, "postTrashcansCleanUp");
  open("View details for media-archive");
  await vi.waitFor(() => expect(button("Clean up trashcan")).toBeTruthy());
  button("Clean up trashcan").click();
  await vi.waitFor(() => expect(button("Clean up")).toBeTruthy());
  expect(document.body.textContent).toContain("This cannot be undone");
  expect(cleanup).not.toHaveBeenCalled();
  request.mockResolvedValueOnce(failure());
  button("Clean up").click();
  await vi.waitFor(() => expect(document.body.textContent).toContain("Temporarily unavailable"));
  button("Clean up").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Scheduled"));
  expect(cleanup).toHaveBeenCalledTimes(2);
  expect(button("Clean up trashcan")).toBeUndefined();
});

it("shows an empty history without offering a nonexistent latest recovery point", async () => {
  const restore = vi.spyOn(DefaultService, "getRestore");
  open("View details for metrics");
  await vi.waitFor(() => expect(button("Jobs")).toBeTruthy());
  button("Jobs").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("No jobs yet"));
  expect(dialog()?.querySelector(".ui-pagination")).toBeNull();
  button("Recovery").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("No recoverable jobs"));
  expect(button("Preview latest").disabled).toBe(true);
  button("Preview latest").click();
  expect(restore).not.toHaveBeenCalled();
});

it("searches to the end of a large recovery history without changing what Preview latest means", async () => {
  request.mockImplementation(createMockFetch({ scenario: "large" }));
  const restore = vi.spyOn(DefaultService, "getRestore");
  open("View details for orders");
  await vi.waitFor(() => expect(button("Recovery")).toBeTruthy());
  button("Recovery").focus();
  await vi.waitFor(() => expect(button("Preview latest").disabled).toBe(false));
  const oldest = "demo-1-job-240";
  await enter("Search recovery points", oldest);
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("100 jobs checked"));
  button("Search older jobs").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("200 jobs checked"));
  button("Search older jobs").click();
  await vi.waitFor(() => expect(dialog()?.querySelector("tbody")?.textContent).toContain(oldest));
  expect(button("Search older jobs")).toBeUndefined();
  button("Preview").click();
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toContain("through " + oldest));
  button("Back to recovery points").click();
  await nextTick();
  expect(field("Search recovery points").value).toBe(oldest);
  button("Preview latest").click();
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toContain("through demo-1-job-5"));
  expect(restore.mock.calls).toEqual([
    ["demo-1", oldest],
    ["demo-1", undefined],
  ]);
});

it("opens a short panel at the recovery summary and restores focus to the selected job", async () => {
  open("View details for orders");
  await vi.waitFor(() => expect(button("Recovery")).toBeTruthy());
  button("Recovery").focus();
  const rowAction = () =>
    dialog()?.querySelector<HTMLButtonElement>('[aria-label="Preview commands for job demo-1-job-10"]');
  await vi.waitFor(() => expect(rowAction()).toBeTruthy());
  const panel = rowAction()!.closest<HTMLElement>('[role="tabpanel"]')!;
  Object.defineProperties(panel, { clientHeight: { value: 356 }, scrollHeight: { value: 510 } });
  panel.scrollTop = 470;
  rowAction()!.click();
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toContain("demo-1-job-10"));
  expect(panel.scrollTop).toBe(0);
  expect(document.activeElement).toBe(button("Back to recovery points"));
  button("Back to recovery points").click();
  await vi.waitFor(() => expect(document.activeElement).toBe(rowAction()));
});

it("keeps a pending preview from taking focus after switching to Details", async () => {
  open("View details for orders");
  await vi.waitFor(() => expect(button("Recovery")).toBeTruthy());
  button("Recovery").focus();
  await vi.waitFor(() => expect(button("Preview latest").disabled).toBe(false));
  const pending = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(pending.promise);
  button("Preview latest").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Generating recovery commands"));
  button("Details").focus();
  await vi.waitFor(() => expect(button("Details").getAttribute("aria-selected")).toBe("true"));
  pending.resolve(Response.json({ backup_id: "demo-1", actions: [{ action: "mock preview" }] }));
  await vi.waitFor(() => expect(dialog()?.querySelector("textarea")?.value).toBe("mock preview"));
  expect(document.activeElement).toBe(button("Details"));
  button("Recovery").focus();
  await vi.waitFor(() => expect(button("Copy commands").disabled).toBe(false));
  expect(dialog()?.querySelector("textarea")?.value).toBe("mock preview");
});

it("keeps Cloud Storage history separate from its bucket recovery commands", async () => {
  const restore = vi.spyOn(DefaultService, "getRestore");
  open("View details for media-archive");
  await vi.waitFor(() => expect(button("Jobs")).toBeTruthy());
  button("Jobs").focus();
  await vi.waitFor(() => expect(dialog()?.querySelector(".source-toggle")).toBeTruthy());
  dialog()!.querySelector<HTMLButtonElement>(".source-toggle")!.click();
  await nextTick();
  expect(dialog()?.textContent).toContain("demo-2-job-1");
  expect(button("Get recovery commands")).toBeUndefined();
  button("Recovery").focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("gs://demo-2-media-archive-backup"));
  expect(dialog()?.querySelector("textarea")?.value).toBe("");
  expect(button("Copy command").disabled).toBe(true);
  expect(button("Download .txt").disabled).toBe(true);
  expect(button("Preview latest")).toBeUndefined();
  field("Destination bucket").focus();
  await enter("Destination bucket", "gs://");
  expect(field("Destination bucket").hasAttribute("aria-invalid")).toBe(false);
  expect(button("Copy command").disabled).toBe(true);
  field("Destination bucket").blur();
  await nextTick();
  expect(field("Destination bucket").getAttribute("aria-invalid")).toBe("true");
  await enter("Destination bucket", "gs://restore-staging/");
  expect(dialog()?.querySelector("textarea")?.value).toBe(
    "gcloud transfer jobs create gs://demo-2-media-archive-backup gs://restore-staging",
  );
  button("Details").focus();
  await vi.waitFor(() => expect(button("Details").getAttribute("aria-selected")).toBe("true"));
  button("Recovery").focus();
  await vi.waitFor(() => expect(field("Destination bucket").value).toBe("gs://restore-staging/"));
  await enter("Destination bucket", "demo-2-media-archive-backup");
  expect(dialog()?.textContent).toContain("different from the backup bucket");
  expect(dialog()?.querySelector("textarea")?.value).toBe("");
  expect(button("Copy command").disabled).toBe(true);
  button("Use original bucket").click();
  await nextTick();
  expect(field("Destination bucket").value).toBe("media-archive");
  expect(dialog()?.textContent).toContain("may replace objects");
  expect(button("Copy command").disabled).toBe(false);
  button("Use a different bucket").click();
  await nextTick();
  expect(field("Destination bucket").value).toBe("");
  expect(document.activeElement).toBe(field("Destination bucket"));
  expect(button("Copy command").disabled).toBe(true);
  expect(dialog()?.querySelector("textarea")?.value).toBe("");
  expect(restore).not.toHaveBeenCalled();
});
