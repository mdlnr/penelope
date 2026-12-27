// @vitest-environment jsdom
import App from "@/App.vue";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

it("starts in mock mode, signs in and keeps a paused backup on refresh without any network requests", async () => {
  vi.stubEnv("MODE", "mock");
  const network = vi.fn();
  vi.stubGlobal("fetch", network);
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(App);
  const button = (label: string) =>
    Array.from(root.querySelectorAll("button")).find((el) => el.textContent?.trim() === label);
  const row = () => root.querySelector('[aria-label="View details for orders"]')?.closest("tr");
  try {
    const { registerPlugins } = await import("@/plugins");
    await registerPlugins(app);
    app.mount(root);
    expect(root.textContent).toContain("Mock data");
    await vi.waitFor(() => expect(row()?.textContent).toContain("Running"), { timeout: 3000 });
    expect(root.textContent).toContain("demo@example.com");
    row()!.querySelector<HTMLInputElement>('input[type="checkbox"]')!.click();
    await vi.waitFor(() => expect(button("Pause")?.disabled).toBe(false));
    button("Pause")!.click();
    await vi.waitFor(() => expect(row()?.textContent).toContain("Paused"));
    button("Refresh")!.click();
    await nextTick();
    expect(button("Refresh")?.disabled).toBe(true);
    await vi.waitFor(() => expect(button("Refresh")?.disabled).toBe(false));
    expect(row()?.textContent).toContain("Paused");
    expect(network).not.toHaveBeenCalled();
  } finally {
    app.unmount();
    root.remove();
    vi.unstubAllEnvs();
    vi.unstubAllGlobals();
  }
});
