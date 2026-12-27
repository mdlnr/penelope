<script setup lang="ts" generic="Row extends object">
import { ArrowDown, ArrowUp, ArrowUpDown, ChevronLeft, ChevronRight } from "@lucide/vue";
import { computed, nextTick, ref, watch } from "vue";

import UiButton from "./UiButton.vue";
import UiEmptyState from "./UiEmptyState.vue";
import UiProgress from "./UiProgress.vue";
import { useUiLocale } from "./i18n/useUiLocale";
import type { PageRequest, TableColumn } from "./types";

const { locale, messages } = useUiLocale();

const props = defineProps<{
  label: string;
  rows: readonly Row[];
  columns: readonly TableColumn<Row>[];
  rowKey: (row: Row) => string | number;
  /** Render the row-details slot immediately below an expanded row. */
  isExpanded?: (row: Row) => boolean;
  query?: string;
  /** Reset the page when filters applied by the parent change. */
  resetKey?: string;
  loading?: boolean;
  pageSize?: number;
  /** Supply total for server-side pagination. The server owns filtering and ordering. */
  total?: number;
}>();
const emit = defineEmits<{ pageChange: [request: PageRequest]; visibleRows: [rows: readonly Row[]] }>();

const page = ref(1);
const size = ref(props.pageSize ?? 25);
const sizes = computed(() => [...new Set([10, 25, 50, 100, props.pageSize ?? 25])].sort((a, b) => a - b));
const server = computed(() => props.total !== undefined);
const sortKey = ref("");
const ascending = ref(true);
const region = ref<HTMLElement>();
let revealAfterLoad = false;
const collator = computed(() => new Intl.Collator(locale.value, { numeric: true, sensitivity: "base" }));
const number = computed(() => new Intl.NumberFormat(locale.value));

function value(row: Row, column: TableColumn<Row>) {
  if (column.value) return column.value(row);
  return row[column.key as keyof Row];
}

// Keep the first result in sight when the controls were used far down a long table.
async function revealStart(focus = false) {
  await nextTick();
  if (!region.value || region.value.getBoundingClientRect().top >= 0) return;
  if (focus) region.value.focus({ preventScroll: true });
  region.value.scrollIntoView({ block: "start", inline: "nearest" });
}

function goToPage(next: number) {
  page.value = next;
  revealPage();
}

function revealPage() {
  // The server may clear the table while fetching. Wait for the new rows before scrolling.
  if (server.value) revealAfterLoad = true;
  else revealStart(true);
}

function setSort(key: string, asc = true) {
  if (server.value || props.loading) return;
  sortKey.value = key;
  ascending.value = asc;
  page.value = 1;
  revealStart();
}

function changeSort(key: string) {
  if (sortKey.value !== key) setSort(key);
  else if (ascending.value) setSort(key, false);
  else setSort("");
}

const matches = computed(() => {
  if (server.value) return props.rows;
  const query = props.query?.trim().toLocaleLowerCase(locale.value);
  const filtered = query
    ? props.rows.filter((row) =>
        props.columns.some((column) =>
          String(value(row, column) ?? "")
            .toLocaleLowerCase(locale.value)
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
        : collator.value.compare(String(first ?? ""), String(second ?? ""));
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
watch([size, () => props.query, () => props.resetKey], () => (page.value = 1));
watch(pages, (next) => (page.value = Math.min(page.value, next)));
watch([page, size, () => props.resetKey], () => {
  if (region.value) region.value.scrollTop = 0;
});
watch(
  rowsOnPage,
  (rows) => {
    emit("visibleRows", rows);
    if (revealAfterLoad && rows.length) {
      revealAfterLoad = false;
      if (server.value) revealStart(true);
    }
  },
  { immediate: true },
);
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
    <UiProgress v-if="loading" :label="messages.table.loadingLabel(label)" />
    <div ref="region" class="ui-table-scroll" role="region" :aria-label="label" tabindex="0">
      <table class="ui-table" :aria-label="label">
        <thead>
          <tr>
            <th
              v-for="column in columns"
              :key="column.key"
              scope="col"
              :data-column="column.key"
              :data-align="column.align"
              :aria-sort="column.key === sortKey ? (ascending ? 'ascending' : 'descending') : undefined"
            >
              <slot
                :name="`header-${column.key}`"
                :rows="rowsOnPage"
                :sort-key="sortKey"
                :ascending="ascending"
                :set-sort="setSort"
              >
                <button
                  v-if="!server && column.sortable !== false"
                  class="ui-sort"
                  type="button"
                  :disabled="loading"
                  @click="changeSort(column.key)"
                >
                  <span :class="{ 'ui-sr-only': column.hideLabel }">{{ column.label }}</span>
                  <component
                    :is="column.key !== sortKey ? ArrowUpDown : ascending ? ArrowUp : ArrowDown"
                    aria-hidden="true"
                  />
                </button>
                <span v-else :class="{ 'ui-sr-only': column.hideLabel }">{{ column.label }}</span>
              </slot>
            </th>
          </tr>
        </thead>
        <tbody>
          <template v-for="row in rowsOnPage" :key="rowKey(row)">
            <tr :data-expanded="isExpanded?.(row) || undefined">
              <td v-for="column in columns" :key="column.key" :data-align="column.align" :data-column="column.key">
                <slot :name="column.key" :row="row" :value="value(row, column)">{{ value(row, column) ?? "—" }}</slot>
              </td>
            </tr>
            <tr v-if="$slots['row-details'] && isExpanded?.(row)" class="ui-row-details">
              <td :colspan="columns.length"><slot name="row-details" :row="row" /></td>
            </tr>
          </template>
        </tbody>
      </table>
    </div>
    <template v-if="!rowsOnPage.length">
      <UiEmptyState v-if="loading" :title="messages.table.loading" />
      <slot v-else name="empty"><UiEmptyState :title="messages.table.empty" /></slot>
    </template>
    <div v-if="count" class="ui-pagination">
      <label
        >{{ messages.table.rowsPerPage }}
        <select v-model.number="size" class="ui-control" :disabled="loading" @change="revealPage">
          <option v-for="option in sizes" :key="option" :value="option">{{ number.format(option) }}</option>
        </select>
      </label>
      <span role="status">{{
        messages.table.range(
          number.format(offset + 1),
          number.format(Math.min(offset + size, count)),
          number.format(count),
        )
      }}</span>
      <div class="ui-actions">
        <UiButton
          variant="outline"
          size="icon"
          :aria-label="messages.table.previousPage"
          :disabled="loading || page === 1"
          @click="goToPage(page - 1)"
        >
          <ChevronLeft aria-hidden="true" />
        </UiButton>
        <UiButton
          variant="outline"
          size="icon"
          :aria-label="messages.table.nextPage"
          :disabled="loading || page === pages"
          @click="goToPage(page + 1)"
        >
          <ChevronRight aria-hidden="true" />
        </UiButton>
      </div>
    </div>
  </div>
</template>
