// @vitest-environment jsdom
import BackupCreateDialog from "@/components/BackupCreateDialog.vue";
import { createMockFetch } from "@/mocks/api";
import { BackupStatus, BackupStrategy, BackupType, DefaultService } from "@/models/api";
import { useNotificationsStore, usePrincipalStore } from "@/stores";
import { createPinia } from "pinia";
import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { type App, createApp, h, nextTick, ref } from "vue";

import { stubTooltipLayout } from "../packages/ui/tests/resizeObserver";

vi.mock("vue-echarts", () => ({ default: { render: () => null } }));

const root = document.createElement("div");
const created = vi.fn();
const request = vi.fn<typeof fetch>();
const visible = ref(false);
let app: App;

beforeEach(async () => {
  request.mockReset().mockImplementation(createMockFetch({ scenario: "empty" }));
  vi.stubGlobal("fetch", request);
  const pinia = createPinia();
  await usePrincipalStore(pinia).principal.initPrincipal();
  visible.value = false;
  document.body.append(root);
  app = createApp({
    render: () =>
      h(BackupCreateDialog, {
        modelValue: visible.value,
        "onUpdate:modelValue": (value: boolean) => (visible.value = value),
        onCreated: created,
      }),
  });
  app.use(pinia).mount(root);
});

afterEach(() => {
  app.unmount();
  root.remove();
  created.mockClear();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
const button = (text: string) =>
  Array.from(document.querySelectorAll<HTMLButtonElement>('[role="dialog"] button')).find(
    (element) => element.textContent?.trim() === text,
  )!;
function field(label: string) {
  const item = Array.from(document.querySelectorAll("label")).find((el) => el.textContent?.trim().startsWith(label));
  return item?.control as HTMLInputElement | HTMLSelectElement;
}
async function setField(label: string, value: string) {
  const input = field(label);
  input.value = value;
  input.dispatchEvent(new Event(input instanceof HTMLSelectElement ? "change" : "input", { bubbles: true }));
  await nextTick();
  return input;
}
async function open() {
  visible.value = true;
  await vi.waitFor(() => expect(field("Project")).toBeTruthy());
}
async function selectSource(type: "Cloud Storage" | "BigQuery", name: string) {
  field(type).click();
  await setField("Project", "demo-analytics");
  const label = type === "BigQuery" ? "Dataset" : "Bucket name";
  await vi.waitFor(() => expect(field(label).disabled).toBe(false));
  await setField(label, name);
}
async function schedule(strategy: BackupStrategy) {
  await setField("RPO", "24");
  await setField("RTO", "60");
  await setField("Strategy", strategy);
}
async function selectStorage() {
  await setField("Storage class", "REGIONAL");
  await setField("Storage region", "EU");
}
async function addTag(label: string, value: string) {
  const input = await setField(label, value);
  input.dispatchEvent(new KeyboardEvent("keydown", { key: "Enter", cancelable: true, bubbles: true }));
  await nextTick();
}

it("compares all strategies without changing the draft and closes help before the dialog on Escape", async () => {
  stubTooltipLayout();
  await open();
  const compare = button("Compare strategies");
  const tooltip = () => document.querySelector('[role="tooltip"]')?.textContent;
  compare.focus();
  await vi.waitFor(() => expect(tooltip()).toMatch(/Recurring snapshot.+One-time snapshot.+Hourly mirror/));
  expect(field("Strategy").value).toBe("");
  compare.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(tooltip()).toBeUndefined());
  expect(document.activeElement).toBe(compare);
  expect(dialog()).toBeTruthy();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.SNAPSHOT);
  await setField("Interval", "4");
  compare.click();
  await nextTick();
  expect(tooltip()).toContain("backup’s trash");
  expect(tooltip()).toContain("Keep deleted files");
  compare.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(tooltip()).toBeUndefined());
  expect(button("Discard changes")).toBeUndefined();
  expect(field("Interval").value).toBe("4");
  expect(field("Bucket name").value).toBe("audit-logs");
  expect(created).not.toHaveBeenCalled();
});

it("explains the selected strategy, destination and retention for each source", async () => {
  stubTooltipLayout();
  await open();
  const help = async (label: string) => {
    const trigger = dialog()!.querySelector<HTMLButtonElement>(`[aria-label="Help for ${label}"]`)!;
    trigger.click();
    await nextTick();
    const content = document.getElementById(trigger.getAttribute("aria-describedby")!)?.textContent;
    trigger.click();
    await vi.waitFor(() => expect(document.querySelector('[role="tooltip"]')?.textContent).toBeUndefined());
    return content;
  };
  await selectSource("BigQuery", "events");
  await schedule(BackupStrategy.SNAPSHOT);
  expect(dialog()?.textContent).toContain("separate copy of each table");
  expect(dialog()?.textContent).toContain("can’t switch strategies after creation");
  await setField("Interval", "6");
  expect(dialog()?.textContent).toContain("4 scheduled runs per day");
  expect(await help("Interval (hours)")).toContain("your 24-hour RPO");
  await setField("Interval", "48");
  expect(dialog()?.textContent).toContain("Every 2 days");
  expect(await help("Retention (days)")).toContain("table export has no age limit");
  await setField("Retention", "1");
  expect(await help("Retention (days)")).toContain("table export expires after 1 day.");
  field("Use native").click();
  await nextTick();
  expect(await help("Retention (days)")).toContain("existing snapshots");
  await setField("Strategy", BackupStrategy.MIRROR);
  expect(dialog()?.textContent).toContain("tables or partitions to Cloud Storage every hour");
  expect(await help("Retention (days)")).toContain("unchanged files");
  await setField("Strategy", BackupStrategy.ONESHOT);
  expect(dialog()?.textContent).toContain("before a migration");
  await setField("Retention", "14");
  expect(await help("Retention (days)")).toMatch(/expires after 14 days.+no later snapshot/);
  field("Cloud Storage").click();
  await setField("Strategy", BackupStrategy.SNAPSHOT);
  expect(await help("Retention (days)")).toContain("replace the old copy");
  expect(await help("RPO (hours)")).toContain("recovery point objective");
  expect(await help("RTO (minutes)")).toContain("recovery time objective");
});

it("explains redundant archive delays without blocking or rewriting the selected settings", async () => {
  await open();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.SNAPSHOT);
  await setField("Interval", "24");
  await selectStorage();
  await setField("Retention", "7");
  field("Archive after").closest("details")!.open = true;
  await setField("Archive after", "30");
  expect(dialog()?.textContent).toContain("Files expire after 7 days");
  expect(field("Archive after").value).toBe("30");
  expect(button("Create").disabled).toBe(false);
  await setField("Archive after", "7");
  expect(dialog()?.textContent).toContain("Files expire after 7 days");
  await setField("Strategy", BackupStrategy.MIRROR);
  expect(dialog()?.textContent).not.toContain("Files expire after");
  await setField("Storage class", "ARCHIVE");
  expect(dialog()?.textContent).toContain("already use Archive storage");
  await setField("Archive after", "0");
  expect(dialog()?.textContent).not.toContain("already use Archive storage");
});

it("saves pasted paths once and commits the pending path on submit", async () => {
  const create = vi.spyOn(DefaultService, "postBackups");
  await open();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.ONESHOT);
  await selectStorage();
  const input = field("Include paths");
  input.closest("details")!.open = true;
  input.focus();
  await setField("Include paths", "pending/");
  input.dispatchEvent(
    Object.assign(new Event("paste", { bubbles: true, cancelable: true }), {
      clipboardData: { getData: () => "events/\nreports/archive/\nevents/" },
    }),
  );
  await nextTick();
  expect(input.value).toBe("pending/");
  button("Create").click();
  await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
  expect(create).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      gcs_options: { bucket: "audit-logs", include_prefixes: ["events/", "reports/archive/", "pending/"] },
    }),
  );
});

it("validates the backup form and keeps evaluation separate from creation", async () => {
  const create = vi.spyOn(DefaultService, "postBackups");
  await open();
  button("Create").click();
  expect(create).not.toHaveBeenCalled();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.ONESHOT);
  await selectStorage();
  await setField("Retention", "7");
  expect(dialog()?.textContent).toContain("one-time backup will expire");
  expect(document.querySelector("form")!.checkValidity()).toBe(true);
  button("Evaluate").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("€0.14"));
  expect(dialog()?.querySelector(".summary")?.textContent).toContain("7 days");
  expect(dialog()?.querySelector(".facts")?.textContent).not.toContain("Retention");
  expect(dialog()?.textContent).toContain("Storage over 12 months");
  expect(dialog()?.textContent).toContain("Sample schedule check");
  expect(document.activeElement?.getAttribute("aria-label")).toBe("Backup evaluation");
  expect(create).not.toHaveBeenCalled();
  button("Create").click();
  await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
  expect(create).toHaveBeenCalledExactlyOnceWith(
    expect.objectContaining({
      project: "demo-analytics",
      type: BackupType.CLOUD_STORAGE,
      gcs_options: { bucket: "audit-logs" },
      strategy: BackupStrategy.SNAPSHOT,
      snapshot_options: { frequency_in_hours: 0, lifetime_in_days: 7 },
      recovery_time_objective: 60,
      recovery_point_objective: 24,
    }),
  );
  expect((await DefaultService.getBackups()).backups).toHaveLength(1);
});

it("reviews a native snapshot without storage configuration and preserves edits when returning", async () => {
  vi.spyOn(DefaultService, "getConfigRegions").mockRejectedValueOnce(new Error());
  const costs = vi.spyOn(DefaultService, "postBackupsCalculate");
  await open();
  expect(button("Retry storage options")).toBeTruthy();
  await selectSource("BigQuery", "events");
  await schedule(BackupStrategy.SNAPSHOT);
  await setField("Interval", "12");
  await setField("Description", "Analytics events");
  field("Use native").click();
  await nextTick();
  expect(button("Retry storage options")).toBeUndefined();
  expect(dialog()?.textContent).toContain("source dataset (events) use a separate dataset");
  dialog()!.querySelector("summary")!.click();
  await addTag("Include tables", "sales");
  await addTag("Exclude tables", "sales");
  expect(dialog()?.textContent).toContain("sales is also included");
  expect(button("Create").disabled).toBe(true);
  dialog()!.querySelector<HTMLButtonElement>('[aria-label="Clear Exclude tables"]')!.click();
  await nextTick();
  button("Evaluate").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample schedule check"));
  expect(dialog()?.textContent).toContain("Every 12 h");
  expect(dialog()?.textContent).toContain("does not cover native");
  expect(costs).not.toHaveBeenCalled();
  button("Back to settings").click();
  await nextTick();
  expect(document.activeElement).toBe(field("BigQuery"));
  expect(field("Description").value).toBe("Analytics events");
  expect(field("Interval").value).toBe("12");
  expect((await DefaultService.getBackups()).backups).toHaveLength(0);
  button("Create").click();
  await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
  const [backup] = (await DefaultService.getBackups()).backups!;
  expect(backup.target).toBeUndefined();
  expect(backup.bigquery_options).toMatchObject({
    dataset: "events",
    use_native_table_snapshots: true,
    table: ["sales"],
  });
  expect(backup.snapshot_options).toEqual({ frequency_in_hours: 12 });
});

it("validates mirror paths and archived storage, then includes the last typed path on direct creation", async () => {
  const costs = vi.spyOn(DefaultService, "postBackupsCalculate");
  await open();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.MIRROR);
  await setField("Retention", "30");
  expect(dialog()?.textContent).toContain("all mirrored data can expire");
  await selectStorage();
  const filters = field("Include paths").closest("details")!;
  filters.open = true;
  await addTag("Include paths", "logs");
  await addTag("Exclude paths", "logs/");
  expect(button("Create").disabled).toBe(true);
  dialog()!.querySelector<HTMLButtonElement>('[aria-label="Clear Exclude paths"]')!.click();
  await nextTick();
  const options = field("Archive after").closest("details")!;
  options.open = true;
  const secondary = field("Secondary storage") as HTMLSelectElement;
  expect(secondary.disabled).toBe(true);
  await setField("Storage region", "EUROPE-WEST1");
  expect(Array.from(secondary.options, (option) => option.value)).toEqual(["", "EUROPE-WEST3"]);
  await setField("Secondary storage", "EUROPE-WEST3");
  await setField("Storage region", "EUROPE-WEST3");
  expect(secondary.value).toBe("");
  await setField("Secondary storage", "EUROPE-WEST1");
  await setField("Storage region", "EU");
  expect(secondary.disabled).toBe(true);
  expect(secondary.value).toBe("");
  await setField("Storage region", "EUROPE-WEST3");
  await setField("Secondary storage", "EUROPE-WEST1");
  await setField("Archive after", "-1");
  options.open = false;
  button("Create").click();
  expect(options.open).toBe(true);
  expect(created).not.toHaveBeenCalled();
  await setField("Archive after", "10");
  const pending = await setField("Exclude paths", "logs/temp/");
  pending.focus();
  button("Create").click();
  await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
  expect(costs).not.toHaveBeenCalled();
  const [backup] = (await DefaultService.getBackups()).backups!;
  expect(backup.gcs_options).toEqual({
    bucket: "audit-logs",
    include_prefixes: ["logs"],
    exclude_prefixes: ["logs/temp/"],
  });
  expect(backup.target).toEqual({
    storage_class: "REGIONAL",
    region: "EUROPE-WEST3",
    dual_region: "EUROPE-WEST1",
    archive_ttm: 10,
  });
  expect(backup.mirror_options).toEqual({ lifetime_in_days: 30 });
  expect(backup.snapshot_options).toBeUndefined();
});

it("discards stale source results and clears filters when changing sources", async () => {
  await open();
  await setField("Project", "demo-analytics");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Data team"));
  const previous = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(previous.promise);
  field("BigQuery").click();
  await vi.waitFor(() => expect(field("Dataset").disabled).toBe(true));
  await setField("Project", "demo-platform");
  await vi.waitFor(() => expect(field("Dataset").textContent).toContain("metrics"));
  previous.resolve(Response.json({ datasets: ["stale"] }));
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Platform team"));
  await setField("Dataset", "metrics");
  field("Include tables").closest("details")!.open = true;
  await addTag("Include tables", "first");
  expect(dialog()?.textContent).toContain("1 included");
  await setField("Dataset", "usage");
  expect(field("Dataset").textContent).not.toContain("stale");
  expect(dialog()?.textContent).toContain("All tables");
  await schedule(BackupStrategy.ONESHOT);
  field("Use native").click();
  await nextTick();
  expect(field("Storage class")).toBeUndefined();
  await setField("Strategy", BackupStrategy.MIRROR);
  expect(field("Use native")).toBeUndefined();
  expect(field("Storage class")).toBeTruthy();
  field("Cloud Storage").click();
  await vi.waitFor(() => expect(field("Bucket name").textContent).toContain("media-archive"));
  expect(field("Bucket name").value).toBe("");
  expect(field("Include tables")).toBeUndefined();
});

it("retries unavailable options independently and preserves the draft on a failed creation", async () => {
  const regions = vi.spyOn(DefaultService, "getConfigRegions").mockRejectedValueOnce(new Error());
  const projects = vi.spyOn(DefaultService, "getSourceProject").mockRejectedValueOnce(new Error());
  const buckets = vi
    .spyOn(DefaultService, "getBuckets")
    .mockResolvedValueOnce({ buckets: [] })
    .mockRejectedValueOnce(new Error());
  await open();
  await setField("Description", "Scheduled logs");
  field("Cloud Storage").click();
  await setField("Project", "demo-analytics");
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("No buckets are available"));
  expect(button("Create").disabled).toBe(true);
  button("Retry sources").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Could not load sources."));
  button("Retry sources").click();
  await vi.waitFor(() => expect(field("Bucket name").disabled).toBe(false));
  await setField("Bucket name", "audit-logs");
  button("Retry details").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Data team"));
  button("Retry storage options").click();
  await vi.waitFor(() => expect(field("Storage region").disabled).toBe(false));
  expect(regions).toHaveBeenCalledTimes(2);
  expect(projects).toHaveBeenCalledTimes(2);
  expect(buckets).toHaveBeenCalledTimes(3);
  await schedule(BackupStrategy.ONESHOT);
  await selectStorage();
  request.mockResolvedValueOnce(Response.json({ error: { message: "Temporarily unavailable" } }, { status: 503 }));
  const create = vi.spyOn(DefaultService, "postBackups");
  button("Create").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Could not create backup. Temporarily unavailable"));
  expect(field("Description").value).toBe("Scheduled logs");
  expect(field("Bucket name").value).toBe("audit-logs");
  expect(created).not.toHaveBeenCalled();
  const pending = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(pending.promise);
  button("Retry").click();
  await vi.waitFor(() => expect(button("Creating…").disabled).toBe(true));
  expect(button("Cancel").disabled).toBe(true);
  dialog()!.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  await nextTick();
  expect(document.querySelectorAll('[role="dialog"]')).toHaveLength(1);
  button("Creating…").click();
  expect(create).toHaveBeenCalledTimes(2);
  expect(create.mock.calls[0]).toEqual(create.mock.calls[1]);
  pending.resolve(Response.json({}, { status: 201 }));
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(created).toHaveBeenCalledOnce();
});

it("protects the draft on Escape and starts fresh after an explicit discard", async () => {
  await open();
  const description = await setField("Description", "Keep for later");
  description.focus();
  description.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
  await vi.waitFor(() => expect(button("Keep editing")).toBeTruthy());
  button("Keep editing").click();
  await vi.waitFor(() => expect(document.activeElement).toBe(description));
  expect(description.value).toBe("Keep for later");
  button("Cancel").click();
  await vi.waitFor(() => expect(button("Discard changes")).toBeTruthy());
  button("Discard changes").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  await open();
  expect(field("Description").value).toBe("");
  button("Cancel").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(created).not.toHaveBeenCalled();
});

it("explains missing project access and skips loading unused storage settings", async () => {
  request.mockResolvedValueOnce(Response.json({ User: { Email: "demo@example.com" }, RoleBindings: [] }));
  await usePrincipalStore().principal.initPrincipal();
  const storage = vi.spyOn(DefaultService, "getConfigRegions");
  visible.value = true;
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("No projects available"));
  expect(dialog()?.querySelector("form")).toBeNull();
  expect(button("Create")).toBeUndefined();
  expect(storage).not.toHaveBeenCalled();
  button("Cancel").click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
});

it("warns when the interval exceeds the RPO and limits implicit submission to evaluation", async () => {
  const create = vi.spyOn(DefaultService, "postBackups");
  await open();
  await selectSource("BigQuery", "events");
  await schedule(BackupStrategy.SNAPSHOT);
  await selectStorage();
  const interval = await setField("Interval", "0");
  expect(interval.validity.rangeUnderflow).toBe(true);
  await setField("Interval", "48");
  expect(dialog()?.textContent).toContain("interval exceeds your RPO of 24 h");
  dialog()!.querySelector("form")!.requestSubmit();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample schedule check"));
  expect(dialog()?.textContent).toContain("Failed");
  expect(create).not.toHaveBeenCalled();
  button("Back to settings").click();
  await nextTick();
  await setField("Interval", "12");
  expect(dialog()?.textContent).not.toContain("exceeds your RPO");
});

it.each([
  { status: BackupStatus.NOT_STARTED, color: "success", message: "Backup created" },
  {
    status: BackupStatus.PROVISIONING,
    color: "warning",
    message: "Backup saved. Destination setup will retry automatically.",
  },
])("reports $status after creation without resubmitting the request", async ({ status, color, message }) => {
  const create = vi.spyOn(DefaultService, "postBackups").mockResolvedValue({ status, id: "demo" });
  await open();
  await selectSource("Cloud Storage", "audit-logs");
  await schedule(BackupStrategy.ONESHOT);
  await selectStorage();
  button("Create").click();
  await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
  expect(create).toHaveBeenCalledOnce();
  expect(useNotificationsStore().notifications).toMatchObject([{ message, color }]);
});
