// @vitest-environment jsdom
import { locale } from "@/i18n";
import { createMockFetch } from "@/mocks/api";
import { DefaultService, HealthIndicator } from "@/models/api";
import Health from "@/pages/Health.vue";
import { usePrincipalStore } from "@/stores";
import { createPinia } from "pinia";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

let app: App;
const root = document.createElement("div");
const request = vi.fn<typeof fetch>();
const rows = () => Array.from(root.querySelectorAll<HTMLButtonElement>("tbody button.source"));
const button = (text: string) =>
  Array.from(root.querySelectorAll("button")).find(
    (item) => item.getAttribute("aria-label") === text || item.textContent?.includes(text),
  )!;
function project(name: string) {
  const select = root.querySelector<HTMLSelectElement>(".heading select")!;
  select.value = name;
  select.dispatchEvent(new Event("change", { bubbles: true }));
}

async function start(scenario?: string) {
  request.mockReset().mockImplementation(createMockFetch({ scenario }));
  vi.stubGlobal("fetch", request);
  document.body.append(root);
  app = createApp(Health);
  app.use(createPinia());
  await usePrincipalStore().principal.initPrincipal();
  app.mount(root);
  await vi.waitFor(() => expect(root.querySelector(".sources")?.getAttribute("aria-busy")).toBeNull());
}

afterEach(() => {
  app.unmount();
  root.remove();
  locale.value = "en";
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("filters paged results across the entire report and resets the page when changing projects", async () => {
  const read = vi.spyOn(DefaultService, "getBackupHealth");
  await start("large");
  expect(rows()).toHaveLength(10);
  expect(root.textContent).toContain("1–10 of 65");
  button("Next page").click();
  await vi.waitFor(() => expect(root.textContent).toContain("11–20 of 65"));
  expect(read).toHaveBeenLastCalledWith(undefined, undefined, 1, 10);
  button("Stuck jobs").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(3));
  expect(read).toHaveBeenLastCalledWith(undefined, HealthIndicator.STUCK_JOBS, 0, 10);
  expect(root.textContent).toContain("60 backups");
  expect(button("Stuck jobs").getAttribute("aria-pressed")).toBe("true");
  project("demo-commerce");
  await vi.waitFor(() => expect(root.textContent).toContain("No sources match this indicator"));
  expect(root.textContent).toContain("20 backups");
  button("Clear indicator filter").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(10));
  expect(rows().every((row) => row.textContent?.includes("demo-commerce"))).toBe(true);
  expect(read).toHaveBeenLastCalledWith("demo-commerce", undefined, 0, 10);
});

it("shows source-specific evidence, older unresolved failures and read-only job history", async () => {
  await start();
  button("Sources with unresolved failures").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(2));
  rows()[1].click();
  await nextTick();
  const details = root.querySelector(".ui-row-details")!;
  expect(details.textContent).toContain("demo-7-job-2");
  expect(details.textContent).toContain("demo-7-job-1");
  expect(rows()[1].closest("tr")?.textContent).not.toContain("failed in 24 h");
  rows()[0].click();
  await nextTick();
  expect(root.querySelector(".ui-row-details")?.textContent).toContain("demo-1-job-2");
  button("Backup jobs for orders.completed_orders in demo-analytics").click();
  const dialog = () => document.querySelector<HTMLElement>('[role="dialog"]');
  await vi.waitFor(() => expect(dialog()?.textContent).toContain("sample-demo-1-2"));
  expect(dialog()!.querySelector<HTMLInputElement>('input[type="search"]')?.value).toBe("completed_orders");
  expect(dialog()!.textContent).not.toContain("open_orders");
  // Even a successful job has no recovery action in the monitoring view.
  dialog()!.querySelectorAll<HTMLButtonElement>(".source-toggle")[1].click();
  await nextTick();
  expect(dialog()?.textContent).not.toContain("Get recovery commands");
  expect(request.mock.calls.every(([, options]) => options?.method === "GET")).toBe(true);
});

it("recovers from report errors and switches locale without a new request", async () => {
  await start("health-error");
  expect(root.querySelector('[role="alert"]')?.textContent).toContain("Simulated health report outage");
  button("Try again").click();
  await vi.waitFor(() => expect(rows()).toHaveLength(10));
  const count = request.mock.calls.length;
  locale.value = "de";
  await nextTick();
  expect(root.textContent).toContain("Backup-Zustand");
  expect(root.textContent).toContain("Gefährdet");
  expect(request).toHaveBeenCalledTimes(count);
});

it("distinguishes an empty project from a filtered result", async () => {
  await start("empty");
  expect(root.textContent).toContain("No backups yet");
  expect(root.textContent).toContain("0 backups");
  expect(root.textContent).not.toContain("No sources match");
});

it("discards a late response from a previous project", async () => {
  await start();
  const late = Promise.withResolvers<Response>();
  request.mockReturnValueOnce(late.promise);
  project("demo-platform");
  await vi.waitFor(() => expect(request.mock.lastCall?.[0]).toContain("demo-platform"));
  project("demo-analytics");
  await vi.waitFor(() => expect(rows()).toHaveLength(5));
  late.resolve(Response.json({ error: { message: "old project" } }, { status: 500 }));
  await new Promise((resolve) => setTimeout(resolve, 0));
  expect(rows().every((row) => row.textContent?.includes("demo-analytics"))).toBe(true);
  expect(root.textContent).not.toContain("old project");
});

it("returns to the dashboard after opening /health before sign-in", async () => {
  const { default: Shell } = await import("@/App.vue");
  history.replaceState(null, "", "/health");
  vi.stubGlobal("fetch", createMockFetch());
  const { registerPlugins } = await import("@/plugins");
  app = createApp(Shell);
  document.body.append(root);
  await registerPlugins(app);
  app.mount(root);
  await vi.waitFor(() => expect(rows()).toHaveLength(10), { timeout: 3000 });
  expect(location.pathname).toBe("/health");
  expect(root.querySelector("nav [aria-current]")?.textContent).toBe("Health");
  root.querySelector<HTMLAnchorElement>('nav a[href="/"]')!.click();
  await vi.waitFor(() => expect(root.querySelector("h1")?.textContent).toBe("Backups"));
});
