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
  const onPageChange = vi.fn();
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
        query: query.value,
      }),
  });
  app.mount(root);
  return { root, query, onPageChange };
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
