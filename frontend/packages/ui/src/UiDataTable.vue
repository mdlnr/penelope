<script setup lang="ts" generic="Row extends object">
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight } from "@lucide/vue";
import { computed, ref, watch } from "vue";

import UiButton from "./UiButton.vue";
import UiEmptyState from "./UiEmptyState.vue";
import UiProgress from "./UiProgress.vue";
import type { PageRequest, TableColumn } from "./types";

const props = defineProps<{
  label: string;
  rows: readonly Row[];
  columns: readonly TableColumn<Row>[];
  rowKey: (row: Row) => string | number;
  query?: string;
  loading?: boolean;
  pageSize?: number;
  /** Supply total for server-side pagination. The server owns filtering and ordering. */
  total?: number;
}>();
const emit = defineEmits<{ pageChange: [request: PageRequest] }>();

const page = ref(1);
const size = ref(props.pageSize ?? 25);
const sizes = computed(() => [...new Set([10, 25, 50, 100, props.pageSize ?? 25])].sort((a, b) => a - b));
const server = computed(() => props.total !== undefined);
const sortKey = ref("");
const ascending = ref(true);
const collator = new Intl.Collator(undefined, { numeric: true, sensitivity: "base" });

function value(row: Row, column: TableColumn<Row>) {
  if (column.value) return column.value(row);
  return row[column.key as keyof Row];
}

function changeSort(key: string) {
  if (sortKey.value !== key) {
    sortKey.value = key;
    ascending.value = true;
  } else if (ascending.value) {
    ascending.value = false;
  } else {
    sortKey.value = "";
  }
  page.value = 1;
}

const matches = computed(() => {
  if (server.value) return props.rows;
  const query = props.query?.trim().toLocaleLowerCase();
  const filtered = query
    ? props.rows.filter((row) =>
        props.columns.some((column) =>
          String(value(row, column) ?? "")
            .toLocaleLowerCase()
            .includes(query),
        ),
      )
    : props.rows;
  const column = props.columns.find((entry) => entry.key === sortKey.value);
  if (!column) return filtered;
  return [...filtered].sort((a, b) => {
    const first = value(a, column);
    const second = value(b, column);
    const order =
      typeof first === "number" && typeof second === "number"
        ? first - second
        : collator.compare(String(first ?? ""), String(second ?? ""));
    return ascending.value ? order : -order;
  });
});

const count = computed(() => props.total ?? matches.value.length);
const pages = computed(() => Math.max(1, Math.ceil(count.value / size.value)));
const offset = computed(() => (page.value - 1) * size.value);
const rowsOnPage = computed(() =>
  server.value ? matches.value : matches.value.slice(offset.value, offset.value + size.value),
);

watch(
  () => props.pageSize,
  (next) => (size.value = next ?? 25),
);
watch([size, () => props.query], () => (page.value = 1));
watch(pages, (next) => (page.value = Math.min(page.value, next)));
watch(
  [page, size, server],
  () => {
    if (server.value) emit("pageChange", { page: page.value, pageSize: size.value });
  },
  { immediate: true },
);
</script>

<template>
  <div class="ui-data-table" :aria-busy="loading || undefined">
    <UiProgress v-if="loading" :label="'Loading ' + label" />
    <div class="ui-table-scroll" role="region" :aria-label="label" tabindex="0">
      <table class="ui-table" :aria-label="label">
        <thead>
          <tr>
            <th
              v-for="column in columns"
              :key="column.key"
              scope="col"
              :data-align="column.align"
              :aria-sort="column.key === sortKey ? (ascending ? 'ascending' : 'descending') : undefined"
            >
              <button
                v-if="!server && column.sortable !== false"
                class="ui-sort"
                type="button"
                @click="changeSort(column.key)"
              >
                <span :class="{ 'ui-sr-only': column.hideLabel }">{{ column.label }}</span>
                <component
                  :is="column.key !== sortKey ? ArrowUpDown : ascending ? ArrowUp : ArrowDown"
                  aria-hidden="true"
                />
              </button>
              <span v-else :class="{ 'ui-sr-only': column.hideLabel }">{{ column.label }}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="row in rowsOnPage" :key="rowKey(row)">
            <td v-for="column in columns" :key="column.key" :data-align="column.align">
              <slot :name="column.key" :row="row" :value="value(row, column)">{{ value(row, column) ?? "—" }}</slot>
            </td>
          </tr>
        </tbody>
      </table>
    </div>
    <template v-if="!rowsOnPage.length">
      <UiEmptyState v-if="loading" title="Loading…" />
      <slot v-else name="empty"><UiEmptyState title="No results" /></slot>
    </template>
    <div v-if="count" class="ui-pagination">
      <label
        >Rows per page
        <select v-model.number="size" class="ui-control" :disabled="loading">
          <option v-for="option in sizes" :key="option" :value="option">{{ option }}</option>
        </select>
      </label>
      <span role="status">{{ offset + 1 }}–{{ Math.min(offset + size, count) }} of {{ count }}</span>
      <div class="ui-actions">
        <UiButton
          variant="outline"
          size="icon"
          aria-label="Previous page"
          :disabled="loading || page === 1"
          @click="page--"
        >
          <ChevronLeft aria-hidden="true" />
        </UiButton>
        <UiButton
          variant="outline"
          size="icon"
          aria-label="Next page"
          :disabled="loading || page === pages"
          @click="page++"
        >
          <ChevronRight aria-hidden="true" />
        </UiButton>
      </div>
    </div>
  </div>
</template>
