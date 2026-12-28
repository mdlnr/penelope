// @vitest-environment jsdom
import { createMockFetch } from "@/mocks/api";
import { BackupStatus, BackupType, DefaultService } from "@/models/api";
import Home from "@/pages/Home.vue";
import { useNotificationsStore } from "@/stores";
import { createPinia } from "pinia";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

vi.mock("vue-echarts", () => ({ default: { render: () => null } }));

let app: App;
const root = document.createElement("div");
const request = vi.fn<typeof fetch>();
const sources = () => Array.from(root.querySelectorAll("tbody .source-link"), (link) => link.textContent?.trim());
const pageSelect = () => root.querySelector<HTMLInputElement>("thead input")!;
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
const button = (text: string, parent: ParentNode = root) =>
  Array.from(parent.querySelectorAll("button")).find(
    (element) => element.getAttribute("aria-label") === text || element.textContent?.trim() === text,
  )!;
const control = (label: string, parent: ParentNode = root) =>
  (parent.querySelector(`[aria-label="${label}"]`) ??
    Array.from(parent.querySelectorAll("label")).find((item) => item.textContent?.trim().startsWith(label))
      ?.control) as HTMLInputElement;

async function start(scenario?: string) {
  request.mockReset().mockImplementation(createMockFetch({ scenario }));
  vi.stubGlobal("fetch", request);
  document.body.append(root);
  app = createApp(Home);
  app.use(createPinia()).mount(root);
  await vi.waitFor(() =>
    expect(root.textContent).toContain(
      scenario === "error" ? "Unable to load backups" : scenario === "empty" ? "No backups yet" : "orders",
    ),
  );
}

afterEach(() => {
  app.unmount();
  root.remove();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

async function change(label: string, value: string, parent: ParentNode = root) {
  const field = control(label, parent);
  field.value = value;
  field.dispatchEvent(new Event(field.tagName === "SELECT" ? "change" : "input", { bubbles: true }));
  await nextTick();
}

async function select(name: string) {
  control("Select backup " + name).click();
  await nextTick();
}

it("combines text, status, project and source filters and clears hidden selections", async () => {
  await start();
  await select("orders");
  expect(button("Pause").disabled).toBe(false);
  expect(button("Resume").disabled).toBe(true);
  await change("Search backups", "  cloud STORAGE  platform ");
  expect(sources()).toEqual(["media-archive", "reports-daily"]);
  expect(button("Clear selection")).toBeUndefined();
  await change("Search backups", "");
  await change("Filter by project", "demo-analytics");
  expect(sources()).toHaveLength(4);
  await change("Filter by status", BackupStatus.RUNNING);
  expect(sources()).toHaveLength(3);
  await change("Filter by source", BackupType.BIG_QUERY);
  expect(sources()).toEqual(["orders", "warehouse"]);
  await change("Search backups", "completed_orders");
  expect(sources()).toEqual(["orders"]);
  expect(root.querySelector(".result-count")?.textContent).toContain("1 of 12");
  expect(control("Select backup orders").checked).toBe(false);
  button("Reset filters").click();
  await nextTick();
  expect(sources()).toHaveLength(12);
  await change("Search backups", "missing backup");
  expect(root.textContent).toContain("No matching backups");
  button("Clear filters").click();
  await nextTick();
  expect(control("Search backups").value).toBe("");
  expect(sources()).toHaveLength(12);
});

it("finds destinations, IDs, table names and excluded paths even in collapsed rows", async () => {
  await start("large");
  await change("Search backups", "demo-recovery demo-1-ORDERS-backup");
  expect(sources()).toEqual(["orders"]);
  root.querySelector("summary")!.click();
  expect(root.querySelector("details[open] a")?.getAttribute("href")).toContain("t=open_orders");
  await change("Search backups", "imports/staging/ media-archive");
  expect(sources()).toEqual(["media-archive-production"]);
  expect(root.querySelector("summary")?.textContent).toContain("2 paths · 1 excluded");
  expect(root.querySelector("details")?.textContent).toContain("imports/staging/");
  await change("Search backups", "demo-60");
  expect(sources()).toEqual(["analytics-export-historical-reconciliation-exports"]);
});

it("selects only the eligible backups on one page and keeps sort and page size after filtering", async () => {
  await start("large");
  expect(sources()).toHaveLength(25);
  pageSelect().click();
  await nextTick();
  expect(root.querySelectorAll("tbody input:checked")).toHaveLength(21);
  expect(pageSelect().checked).toBe(true);
  button("Next page").click();
  await nextTick();
  expect(root.textContent).toContain("26–50 of 60");
  expect(root.querySelector("tbody input:checked")).toBeNull();
  expect(button("Clear selection")).toBeUndefined();
  await change("Rows per page", "10");
  await change("Sort backups by", "created");
  expect(sources()[0]).toBe("analytics-export-historical-reconciliation-exports");
  button("Sort descending").click();
  await nextTick();
  expect(sources()[0]).toBe("orders");
  button("Next page").click();
  await nextTick();
  expect(root.textContent).toContain("11–20 of 60");
  await change("Filter by status", BackupStatus.RUNNING);
  expect(root.textContent).toContain("1–10 of 20");
  expect(root.querySelector<HTMLElement>("th[aria-sort=descending]")?.dataset.column).toBe("created");
  await select("orders");
  button("Source").click();
  await nextTick();
  expect(sources()[0]).toBe("audit-logs");
  expect(button("Clear selection")).toBeUndefined();
  expect(control("Sort backups by").value).toBe("source");
});

it("lets a mixed selection be narrowed without applying any changes until Resume is clicked", async () => {
  await start();
  const patch = vi.spyOn(DefaultService, "patchBackups");
  await select("orders");
  expect(pageSelect().indeterminate).toBe(true);
  pageSelect().click();
  await nextTick();
  expect(root.textContent).toContain("10 selected");
  expect(button("Delete").disabled).toBe(false);
  await change("Keep selected backups by status", BackupStatus.PAUSED);
  expect(control("Select backup orders").checked).toBe(false);
  expect(document.activeElement).toBe(button("Resume"));
  expect(root.textContent).toContain("2 selected");
  expect(button("Delete").disabled).toBe(false);
  expect(patch).not.toHaveBeenCalled();
  button("Resume").click();
  await vi.waitFor(() => expect(button("Clear selection")).toBeUndefined());
  expect(patch.mock.calls.map(([body]) => body)).toEqual([
    { backup_id: "demo-3", status: BackupStatus.NOT_STARTED },
    { backup_id: "demo-8", status: BackupStatus.NOT_STARTED },
  ]);
  await change("Filter by status", BackupStatus.PAUSED);
  expect(sources()).toHaveLength(0);
});

it("names the affected backups and confirms a queued deletion", async () => {
  await start();
  const patch = vi.spyOn(DefaultService, "patchBackups");
  await select("orders");
  await select("event-stream");
  button("Delete").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("marked for deletion"));
  expect(dialog()?.textContent).toContain("demo-analytics");
  expect(dialog()?.textContent).toContain("demo-1");
  expect(dialog()?.textContent).toContain("event-stream");
  button("Cancel", dialog()!).click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(patch).not.toHaveBeenCalled();
  await select("event-stream");
  button("Delete").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Delete 1 backup?"));
  expect(dialog()?.textContent).not.toContain("event-stream");
  button("Delete", dialog()!).click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(patch).toHaveBeenCalledExactlyOnceWith({ backup_id: "demo-1", status: BackupStatus.TO_DELETE });
  await vi.waitFor(() => expect(control("Select backup orders")).toBeUndefined());
  await change("Filter by status", BackupStatus.TO_DELETE);
  expect(sources()).toEqual(["orders", "receipts"]);
});

it("keeps actions locked until every request settles, then reports partial failures", async () => {
  await start();
  const patch = vi.spyOn(DefaultService, "patchBackups");
  const pending = Promise.withResolvers<Response>();
  await select("orders");
  await select("media-archive");
  request.mockReturnValueOnce(pending.promise);
  button("Pause").click();
  await nextTick();
  expect(pageSelect().disabled).toBe(true);
  expect(button("Source").disabled).toBe(true);
  expect(control("Search backups").disabled).toBe(true);
  button("Pause").click();
  pending.resolve(Response.json({ error: { code: 503, message: "Temporarily unavailable" } }, { status: 503 }));
  await vi.waitFor(() => expect(button("Clear selection")).toBeUndefined());
  expect(patch).toHaveBeenCalledTimes(2);
  const notices = useNotificationsStore().notifications.map((notice) => notice.message);
  expect(notices).toContain("1 backup paused");
  expect(notices).toContain("Could not update 1 of 2 (orders). Temporarily unavailable");
  await change("Filter by status", BackupStatus.PAUSED);
  expect(sources()).toEqual(["media-archive", "inventory", "reports-daily"]);
});

it("limits concurrent writes on a full selection and refreshes the filtered rows once", async () => {
  await start("large");
  await change("Filter by status", BackupStatus.RUNNING);
  pageSelect().click();
  await nextTick();
  expect(root.textContent).toContain("20 selected");
  const mockFetch = request.getMockImplementation()!;
  const refresh = vi.spyOn(DefaultService, "getBackups");
  let active = 0;
  let peak = 0;
  request.mockImplementation(async (...args) => {
    peak = Math.max(peak, ++active);
    try {
      return await mockFetch(...args);
    } finally {
      active--;
    }
  });
  button("Pause").click();
  await vi.waitFor(() => expect(sources()).toHaveLength(0));
  expect(peak).toBeLessThanOrEqual(6);
  expect(refresh).toHaveBeenCalledOnce();
  expect(useNotificationsStore().notifications.map((notice) => notice.message)).toEqual(["20 backups paused"]);
});

it("allows read-only details and jobs for deleted backups", async () => {
  await start();
  expect(button("Edit backup analytics-export").disabled).toBe(true);
  expect(control("Select backup analytics-export")).toBeUndefined();
  button("View details for analytics-export").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample backup for analytics-export"));
  expect(Array.from(dialog()!.querySelectorAll('[role="tab"]'), (tab) => tab.textContent?.trim())).toEqual([
    "Details",
    "Jobs",
  ]);
  expect(button("Edit backup", dialog()!)).toBeUndefined();
  expect(button("Clean up trashcan", dialog()!)).toBeUndefined();
  button("Jobs", dialog()!).focus();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("sample-demo-12-1"));
  expect(button("Preview", dialog()!)).toBeUndefined();
  dialog()!.querySelector<HTMLButtonElement>(".source-toggle")!.click();
  await nextTick();
  expect(dialog()?.textContent).toContain("demo-12-job-1");
  expect(button("Get recovery commands", dialog()!)).toBeUndefined();
});

it("preserves the full dataset name and current filters across a schedule edit", async () => {
  await start("large");
  const source = "warehouse_historical_reconciliation_exports";
  await change("Filter by project", "demo-analytics");
  await change("Search backups", "warehouse historical");
  expect(sources()).toEqual([source]);
  button("View details for " + source).click();
  await vi.waitFor(() => expect(dialog()?.querySelector("h2")?.textContent).toBe(source));
  button("Edit backup", dialog()!).click();
  await vi.waitFor(() => expect(dialog()?.querySelector("h2")?.textContent).toBe("Edit " + source));
  await change("Interval", "12", dialog()!);
  button("Save changes", dialog()!).click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Every 12 h"));
  button("Close", dialog()!).click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  expect(sources()).toEqual([source]);
  expect(root.querySelector("tbody")?.textContent).toContain("Every 12 h");
  expect(control("Filter by project").value).toBe("demo-analytics");
  expect(control("Search backups").value).toBe("warehouse historical");
});

it("recovers from a list error with an inline retry", async () => {
  await start("error");
  expect(root.textContent).toContain("Simulated outage");
  button("Try again").click();
  await vi.waitFor(() => expect(sources()).toHaveLength(12));
  expect(root.textContent).not.toContain("Unable to load backups");
});

it("distinguishes an empty account from a search with no results", async () => {
  await start("empty");
  expect(button("Create backup").disabled).toBe(false);
  expect(button("Clear filters")).toBeUndefined();
  expect(pageSelect().disabled).toBe(true);
});

it("keeps details, recovery, resume and deletion available when the source disappeared", async () => {
  await start();
  const patch = vi.spyOn(DefaultService, "patchBackups");
  await select("usage");
  expect(button("Pause").disabled).toBe(true);
  expect(button("Delete").disabled).toBe(false);
  expect(button("Resume").disabled).toBe(false);
  button("View details for usage").click();
  await vi.waitFor(() => expect(button("Recovery", dialog()!)).toBeTruthy());
  button("Recovery", dialog()!).focus();
  await vi.waitFor(() => expect(button("Preview latest", dialog()!)?.disabled).toBe(false));
  button("Close", dialog()!).click();
  await vi.waitFor(() => expect(dialog()).toBeNull());
  button("Resume").click();
  await vi.waitFor(() =>
    expect(patch).toHaveBeenCalledExactlyOnceWith({ backup_id: "demo-11", status: BackupStatus.NOT_STARTED }),
  );
  await vi.waitFor(() => expect(button("Clear selection")).toBeUndefined());
});

it("sends only ID and status when pausing and resuming a filtered backup", async () => {
  await start();
  const patch = vi.spyOn(DefaultService, "patchBackups");
  for (const action of ["Pause", "Resume"]) {
    await select("orders");
    expect(button(action).disabled).toBe(false);
    button(action).click();
    await vi.waitFor(() => expect(button("Clear selection")).toBeUndefined());
  }
  expect(patch.mock.calls.map(([body]) => body)).toEqual([
    { backup_id: "demo-1", status: BackupStatus.PAUSED },
    { backup_id: "demo-1", status: BackupStatus.NOT_STARTED },
  ]);
});

it("prevents editing or reselecting a backup pending deletion", async () => {
  await start();
  expect(button("Edit backup receipts").disabled).toBe(true);
  expect(control("Select backup receipts")).toBeUndefined();
  button("View details for receipts").click();
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("Sample backup for receipts"));
  expect(button("Edit backup", dialog()!)).toBeUndefined();
});
