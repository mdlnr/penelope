// @vitest-environment jsdom
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, h, nextTick, ref } from "vue";

import { UiDataTable } from "../src";

const rows = [
  { id: 1, name: "Team 10" },
  { id: 2, name: "Team 2" },
  { id: 3, name: "Other" },
];
type Row = (typeof rows)[number];
let app: App;

function mountTable(total?: number) {
  const root = document.createElement("div");
  const query = ref("");
  const resetKey = ref("");
  const onPageChange = vi.fn();
  const onVisibleRows = vi.fn();
  app = createApp({
    render: () =>
      h(UiDataTable<Row>, {
        label: "Teams",
        columns: [{ label: "Team", key: "name" }],
        rows,
        rowKey: (row: Row) => row.id,
        pageSize: 2,
        total,
        onPageChange,
        onVisibleRows,
        resetKey: resetKey.value,
        query: query.value,
      }),
  });
  app.mount(root);
  return { root, query, resetKey, onPageChange, onVisibleRows };
}

afterEach(() => app.unmount());

it("sorts naturally without mutating input, resets paging on search and renders an empty state", async () => {
  const { root, query, onPageChange } = mountTable();
  const displayed = () => Array.from(root.querySelectorAll("tbody td"), (cell) => cell.textContent);
  const sort = root.querySelector("th button") as HTMLButtonElement;
  expect(displayed()).toEqual(["Team 10", "Team 2"]);
  sort.click();
  await nextTick();
  expect(displayed()).toEqual(["Other", "Team 2"]);
  expect(root.querySelector("th")?.getAttribute("aria-sort")).toBe("ascending");
  sort.click();
  await nextTick();
  expect(root.querySelector("th")?.getAttribute("aria-sort")).toBe("descending");
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  expect(displayed()).toEqual(["Other"]);
  query.value = " TEAM ";
  await nextTick();
  expect(displayed()).toEqual(["Team 10", "Team 2"]);
  query.value = "missing";
  await nextTick();
  expect(root.textContent).toContain("No results");
  expect(rows.map((row) => row.id)).toEqual([1, 2, 3]);
  expect(onPageChange).not.toHaveBeenCalled();
});

it("reports visible rows and brings the start of a long local page back into view", async () => {
  const { root, resetKey, onVisibleRows } = mountTable();
  const region = root.querySelector<HTMLElement>('[role="region"]')!;
  region.scrollIntoView = vi.fn();
  const focus = vi.spyOn(region, "focus");
  expect(onVisibleRows).toHaveBeenCalledExactlyOnceWith(rows.slice(0, 2));
  root.querySelector<HTMLButtonElement>('th[data-column="name"] button')!.click();
  await nextTick();
  expect(onVisibleRows).toHaveBeenLastCalledWith([rows[2], rows[1]]);
  expect(region.scrollIntoView).not.toHaveBeenCalled();
  vi.spyOn(region, "getBoundingClientRect").mockReturnValue(new DOMRect(0, -800, 350, 1200));
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  expect(onVisibleRows).toHaveBeenLastCalledWith([rows[0]]);
  expect(region.scrollIntoView).toHaveBeenCalledOnce();
  expect(focus).toHaveBeenCalledOnce();
  resetKey.value = "new filter";
  await nextTick();
  expect(onVisibleRows).toHaveBeenLastCalledWith([rows[2], rows[1]]);
  expect(region.scrollIntoView).toHaveBeenCalledOnce();
});

it("requests each server page once, resets the page on resize and leaves remote rows unfiltered", async () => {
  const { root, query, onPageChange } = mountTable(12);
  expect(root.querySelector("th button")).toBeNull();
  expect(onPageChange).toHaveBeenCalledExactlyOnceWith({ page: 1, pageSize: 2 });
  query.value = "server-only";
  await nextTick();
  expect(root.querySelectorAll("tbody tr")).toHaveLength(rows.length);
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  expect(onPageChange).toHaveBeenLastCalledWith({ page: 2, pageSize: 2 });
  const select = root.querySelector("select")!;
  select.value = "10";
  select.dispatchEvent(new Event("change"));
  await nextTick();
  expect(onPageChange).toHaveBeenCalledTimes(3);
  expect(onPageChange).toHaveBeenLastCalledWith({ page: 1, pageSize: 10 });
});

it("spans all columns with details without changing the page size or reported rows", async () => {
  const expanded = ref(1);
  const root = document.createElement("div");
  const visible = vi.fn();
  app = createApp({
    render: () =>
      h(
        UiDataTable<Row>,
        {
          label: "Teams",
          columns: [
            { label: "Team", key: "name" },
            { label: "ID", key: "id" },
          ],
          rows,
          pageSize: 2,
          rowKey: (row: Row) => row.id,
          isExpanded: (row: Row) => row.id === expanded.value,
          onVisibleRows: visible,
        },
        { "row-details": ({ row }: { row: Row }) => "Info for " + row.name },
      ),
  });
  app.mount(root);
  expect(root.querySelector(".ui-row-details")?.textContent).toBe("Info for Team 10");
  expect(root.querySelector(".ui-row-details td")?.getAttribute("colspan")).toBe("2");
  expect(root.querySelectorAll("tbody tr")).toHaveLength(3);
  expanded.value = 2;
  await nextTick();
  expect(root.querySelector("[data-expanded] + tr")?.textContent).toBe("Info for Team 2");
  expect(visible).toHaveBeenLastCalledWith(rows.slice(0, 2));
  const region = root.querySelector<HTMLElement>('[role="region"]')!;
  region.scrollTop = 500;
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  await nextTick();
  expect(region.scrollTop).toBe(0);
  expect(root.querySelector(".ui-row-details")).toBeNull();
  expect(visible).toHaveBeenLastCalledWith([rows[2]]);
});

it("reveals the start of a new server page only after rows arrive", async () => {
  const page = ref(rows.slice(0, 2));
  const root = document.createElement("div");
  app = createApp({
    render: () =>
      h(UiDataTable<Row>, {
        label: "Teams",
        columns: [{ label: "Team", key: "name" }],
        rows: page.value,
        total: rows.length,
        pageSize: 2,
        rowKey: (row: Row) => row.id,
      }),
  });
  app.mount(root);
  const region = root.querySelector<HTMLElement>('[role="region"]')!;
  vi.spyOn(region, "getBoundingClientRect").mockReturnValue(new DOMRect(0, -800, 350, 1200));
  region.scrollIntoView = vi.fn();
  root.querySelector<HTMLButtonElement>('[aria-label="Next page"]')!.click();
  page.value = [];
  await nextTick();
  expect(region.scrollIntoView).not.toHaveBeenCalled();
  page.value = rows.slice(2);
  await vi.waitFor(() => expect(region.scrollIntoView).toHaveBeenCalledOnce());
  page.value = rows.slice(2);
  await nextTick();
  expect(region.scrollIntoView).toHaveBeenCalledOnce();
});
