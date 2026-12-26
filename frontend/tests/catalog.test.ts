// @vitest-environment jsdom
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

import Projects from "../catalog/Projects.vue";

it("creates a demo project in a dialog and filters the table", async () => {
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      unobserve() {}
      disconnect() {}
    },
  );
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(Projects);
  const button = (text: string) =>
    Array.from(document.querySelectorAll("button")).find((el) => el.textContent?.trim() === text)!;
  try {
    app.mount(root);
    await nextTick();
    button("New project").click();
    await vi.waitFor(() => expect(document.querySelector('[role="dialog"] input')).toBeTruthy());
    const name = document.querySelector<HTMLInputElement>('[role="dialog"] input')!;
    name.value = "analytics";
    name.dispatchEvent(new Event("input"));
    button("Create project").click();
    await nextTick();
    expect(document.querySelector('[role="dialog"] [role="alert"]')?.textContent).toContain("unique project name");
    name.value = "Demo";
    name.dispatchEvent(new Event("input"));
    button("Create project").click();
    await vi.waitFor(() => expect(root.querySelector("tbody")?.textContent).toContain("Demo"));
    const search = root.querySelector<HTMLInputElement>('input[type="search"]')!;
    search.value = "inventory";
    search.dispatchEvent(new Event("input"));
    await nextTick();
    expect(root.querySelectorAll("tbody tr")).toHaveLength(1);
    expect(root.querySelector("tbody")?.textContent).toContain("Inventory");
  } finally {
    app.unmount();
    root.remove();
    vi.unstubAllGlobals();
  }
});
