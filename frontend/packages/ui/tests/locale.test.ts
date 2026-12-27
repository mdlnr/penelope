// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, h, nextTick, ref } from "vue";

import { UiDataTable, UiDialog, UiLocaleProvider, UiProgress, UiSelect, UiTagsInput, UiToasts } from "../src";
import { stubResizeObserver } from "./resizeObserver";

const root = document.createElement("div");
let app: App;
afterEach(() => {
  app.unmount();
  root.remove();
  vi.unstubAllGlobals();
});

it("changes component text in place, including portaled controls, while preserving input and focus", async () => {
  stubResizeObserver();
  document.body.append(root);
  const locale = ref("en");
  app = createApp({
    render: () =>
      h(UiLocaleProvider, { locale: locale.value }, () =>
        h(UiDialog, { modelValue: true, title: "Teams", loading: true }, () => [
          h(UiTagsInput, { label: "Teams", help: "…", modelValue: ["Design"] }),
          h(UiSelect, { label: "Region", options: ["Europe"] }),
        ]),
      ),
  });
  app.mount(root);
  await vi.waitFor(() => expect(document.querySelector('[aria-label="Close dialog"]')).toBeTruthy());
  const dialog = document.querySelector('[role="dialog"]')!;
  const input = dialog.querySelector("input")!;
  input.focus();
  input.value = "draft";
  input.dispatchEvent(new Event("input"));
  expect(input.placeholder).toBe("Add more…");
  locale.value = "de-AT";
  await nextTick();
  expect(document.activeElement).toBe(input);
  expect(input.value).toBe("draft");
  expect(input.placeholder).toBe("Weitere hinzufügen…");
  expect(dialog.querySelector("option")?.textContent).toBe("Auswählen…");
  expect(dialog.textContent).toContain("Alle kopieren");
  for (const label of [
    "Dialog schließen",
    "Wird geladen",
    "Hilfe zu „Teams“",
    "„Design“ aus „Teams“ entfernen",
    "„Teams“ leeren",
  ]) {
    expect(dialog.querySelector(`[aria-label="${label}"]`)).toBeTruthy();
  }
});

it("keeps overrides scoped and falls back to English for unsupported or malformed tags", async () => {
  const locale = ref("de");
  app = createApp({
    render: () =>
      h("div", [
        h(UiLocaleProvider, { locale: locale.value, messages: { select: { placeholder: "Pick one" } } }, () => [
          h(UiSelect, { label: "Region", options: [] }),
          h(UiSelect, { label: "Region", options: [], loading: true }),
          h(UiProgress, { label: "Custom" }),
          h(UiToasts, { messages: [] }),
        ]),
        h(UiSelect, { label: "Region", options: [] }),
      ]),
  });
  app.mount(root);
  const labels = () => Array.from(root.querySelectorAll("option"), (option) => option.textContent);
  expect(labels()).toEqual(["Pick one", "Wird geladen…", "Select…"]);
  expect(root.querySelector("progress")?.getAttribute("aria-label")).toBe("Custom");
  expect(root.querySelector('[aria-label^="Benachrichtigungen ("]')).toBeTruthy();
  for (const tag of ["fr-FR", "invalid_tag"]) {
    locale.value = tag;
    await nextTick();
    expect(labels()).toEqual(["Pick one", "Loading…", "Select…"]);
  }
});

it("changes collation and pagination in place, preserving sort and page", async () => {
  const locale = ref("sv-SE");
  const rows = [{ name: "Ä" }, { name: "Z" }];
  app = createApp({
    render: () =>
      h(UiLocaleProvider, { locale: locale.value }, () =>
        h(UiDataTable<{ name: string }>, {
          rows,
          label: "Teams",
          columns: [{ label: "Name", key: "name" }],
          pageSize: 1,
          rowKey: (row: { name: string }) => row.name,
        }),
      ),
  });
  app.mount(root);
  root.querySelector("th button")?.dispatchEvent(new MouseEvent("click"));
  await nextTick();
  expect(root.querySelector("td")?.textContent).toBe("Z");
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  expect(root.querySelector("td")?.textContent).toBe("Ä");
  locale.value = "de-DE";
  await nextTick();
  expect(root.querySelector("td")?.textContent).toBe("Z");
  expect(root.textContent).toContain("2–2 von 2");
  expect(root.querySelector('[aria-label="Vorherige Seite"]')).toBeTruthy();
});

it("uses the chosen region for table numbers and passes formatted values to overrides without reloading server data", async () => {
  const locale = ref("de-DE");
  const onPageChange = vi.fn();
  const range = (first: string, last: string, total: string) => `${total} (${first}–${last})`;
  app = createApp({
    render: () =>
      h(UiLocaleProvider, { locale: locale.value, messages: { table: { range } } }, () =>
        h(UiDataTable<{ id: number }>, {
          rows: [{ id: 1 }],
          label: "Teams",
          columns: [{ label: "ID", key: "id" }],
          total: 12345,
          rowKey: (row: { id: number }) => row.id,
          onPageChange,
        }),
      ),
  });
  app.mount(root);
  expect(root.querySelector('[role="status"]')?.textContent).toBe("12.345 (1–25)");
  locale.value = "en-US";
  await nextTick();
  expect(root.querySelector('[role="status"]')?.textContent).toBe("12,345 (1–25)");
  expect(onPageChange).toHaveBeenCalledExactlyOnceWith({ page: 1, pageSize: 25 });
});

it("applies the requested locale when matching both the query and values even without a translation catalog", async () => {
  const locale = ref("tr");
  app = createApp({
    render: () =>
      h(UiLocaleProvider, { locale: locale.value }, () =>
        h(UiDataTable<{ name: string }>, {
          rows: [{ name: "İzmir" }, { name: "Izmir" }],
          label: "Cities",
          columns: [{ label: "City", key: "name" }],
          query: "İZMİR",
          rowKey: (row: { name: string }) => row.name,
        }),
      ),
  });
  app.mount(root);
  expect(root.querySelector("tbody")?.textContent).toBe("İzmir");
  locale.value = "en";
  await nextTick();
  expect(root.textContent).toContain("No results");
});
