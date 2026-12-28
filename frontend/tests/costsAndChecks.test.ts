// @vitest-environment jsdom
import BackupViewDialog from "@/components/BackupViewDialog.vue";
import { createMockFetch } from "@/mocks/api";
import { DefaultService } from "@/models/api";
import { createPinia } from "pinia";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

vi.mock("vue-echarts", () => ({ default: { render: () => null } }));

const root = document.createElement("div");
let app: App;
const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]')!;
const action = (name: string) =>
  Array.from(dialog().querySelectorAll("button")).find(
    (el) => el.getAttribute("aria-label") === name || el.textContent?.trim() === name,
  )!;
const tab = async (name: string) => {
  action(name).focus();
  await vi.waitFor(() => expect(action(name).getAttribute("aria-selected")).toBe("true"));
};
const rows = () => Array.from(dialog().querySelectorAll<HTMLElement>(".checks li"));
const checkFilter = () => dialog().querySelector<HTMLInputElement>('.backup-evaluation input[type="checkbox"]');

async function open(id = "demo-1", scenario?: string) {
  vi.stubGlobal("fetch", createMockFetch({ scenario }));
  document.body.append(root);
  app = createApp(BackupViewDialog, { id });
  app.use(createPinia()).mount(root);
  await vi.waitFor(() => expect(action("Costs & checks")).toBeTruthy());
  await tab("Costs & checks");
}
afterEach(() => {
  app.unmount();
  root.remove();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

it("shows issues first with their details, links to the checks and preserves the filter while visiting other tabs", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  const check = vi.spyOn(DefaultService, "postBackupsCompliance");
  await open();
  await vi.waitFor(() => expect(rows()).toHaveLength(5));
  const jump = dialog().querySelector<HTMLButtonElement>(".jump")!;
  expect(jump.textContent).toContain("4 of 5");
  jump.click();
  expect(document.activeElement?.textContent).toBe("Compliance checks");
  expect(rows()[0].textContent).toContain("Restricted write access");
  expect(rows()[0].querySelector("details")?.open).toBe(true);
  expect(rows()[0].textContent).toContain("the backup project");
  expect(rows()[1].querySelector("details")?.open).toBe(false);
  rows()[1].querySelector("summary")!.click();
  expect(rows()[1].querySelector("details")?.open).toBe(true);
  checkFilter()!.click();
  await nextTick();
  expect(rows()).toHaveLength(1);
  await tab("Details");
  await tab("Costs & checks");
  expect(checkFilter()!.checked).toBe(true);
  expect(rows()).toHaveLength(1);
  expect(calculate).toHaveBeenCalledOnce();
  expect(check).toHaveBeenCalledOnce();
  check.mockResolvedValueOnce({ checks: [{ passed: true, description: "Access restored" }] });
  action("Refresh costs and checks").click();
  await vi.waitFor(() => expect(dialog().textContent).toContain("Access restored"));
  expect(checkFilter()).toBeNull();
  expect(dialog().textContent).toContain("1 of 1");
  expect(calculate).toHaveBeenCalledTimes(2);
  expect(check).toHaveBeenCalledTimes(2);
});

it("switches between a monthly chart and all twelve amounts without another request", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  await open("demo-2");
  await vi.waitFor(() => expect(action("Show monthly table")).toBeTruthy());
  expect(dialog().textContent).toContain("Storage over 12 months");
  expect(dialog().textContent).toContain("€7.20");
  expect(dialog().textContent).toContain("100 GiB");
  expect(checkFilter()).toBeNull();
  action("Show monthly table").click();
  await nextTick();
  const prices = () => dialog().querySelectorAll("table[aria-label='Monthly storage estimates'] td");
  expect(prices()).toHaveLength(12);
  expect(prices()[0].textContent).toBe("€0.60");
  expect(prices()[11].textContent).toBe("€0.60");
  await tab("Jobs");
  await tab("Costs & checks");
  expect(prices()).toHaveLength(12);
  action("Show monthly chart").click();
  await nextTick();
  expect(prices()).toHaveLength(0);
  expect(calculate).toHaveBeenCalledOnce();
});

it("keeps a successful estimate visible when checks fail and retries only the checks", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  const check = vi.spyOn(DefaultService, "postBackupsCompliance");
  await open("demo-1", "checks-error");
  await vi.waitFor(() => expect(action("Retry checks")).toBeTruthy());
  expect(dialog().textContent).toContain("€207.30");
  expect(dialog().textContent).toContain("Could not check backup compliance.");
  expect(dialog().textContent).toContain("Simulated policy service outage.");
  expect(dialog().textContent).not.toContain("0 of 0");
  action("Retry checks").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(5));
  expect(action("Retry checks")).toBeUndefined();
  expect(document.activeElement?.textContent).toBe("Compliance checks");
  expect(check).toHaveBeenCalledTimes(2);
  expect(calculate).toHaveBeenCalledOnce();
});

it("shows checks without calling the storage estimator for native snapshots, including refresh", async () => {
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate");
  const check = vi.spyOn(DefaultService, "postBackupsCompliance");
  await open("demo-3");
  await vi.waitFor(() => expect(rows()).toHaveLength(6));
  expect(rows()[0].textContent).toContain("Native snapshots use the source dataset location.");
  expect(dialog().textContent).toContain("does not cover native BigQuery snapshots");
  expect(dialog().textContent).not.toContain("€0.00");
  action("Refresh checks").click();
  await vi.waitFor(() => expect(check).toHaveBeenCalledTimes(2));
  expect(calculate).not.toHaveBeenCalled();
});

it("distinguishes empty responses, a zero-cost source and a check without a verdict", async () => {
  vi.spyOn(DefaultService, "postBackupsCalculate")
    .mockResolvedValueOnce({ costs: [] })
    .mockResolvedValueOnce({ costs: [{ period: 1, cost: 0, currency: "EUR", size_in_bytes: 0 }] });
  vi.spyOn(DefaultService, "postBackupsCompliance")
    .mockResolvedValueOnce({})
    .mockResolvedValueOnce({ checks: [{ description: "No verdict" }, { description: "Encryption", passed: true }] });
  await open();
  await vi.waitFor(() => expect(dialog().textContent).toContain("No cost estimate is available"));
  expect(dialog().textContent).toContain("No compliance checks are available");
  expect(dialog().textContent).not.toContain("€0.00");
  action("Refresh costs and checks").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(2));
  expect(dialog().textContent).toContain("€0.00");
  expect(dialog().textContent).toContain("0 B");
  expect(dialog().textContent).not.toContain("Transfer per full backup");
  expect(rows()[0].textContent).toContain("Unknown");
  expect(rows()[0].textContent).not.toContain("Failed");
  checkFilter()!.click();
  await nextTick();
  expect(rows()).toHaveLength(1);
  expect(rows()[0].textContent).toContain("No verdict");
});
