<script setup lang="ts">
import SourceName from "@/components/SourceName.vue";
import { sourceLabels } from "@/helpers/backupList";
import { bigqueryLink, cloudStorageLink, projectLink, sourceName } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupType } from "@/models/api";
import { ArrowUpRight, ChevronDown, Database, HardDrive } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ row: Backup }>();
const source = computed(() => sourceName(props.row));
const query = computed(() => props.row.type === BackupType.BIG_QUERY);
const url = computed(() =>
  query.value ? bigqueryLink(props.row.project, source.value) : cloudStorageLink(props.row.project, source.value),
);
const type = computed(() => props.row.type && sourceLabels[props.row.type]);
const included = computed(() =>
  query.value ? props.row.bigquery_options?.table : props.row.gcs_options?.include_prefixes,
);
const excluded = computed(() =>
  query.value ? props.row.bigquery_options?.excluded_tables : props.row.gcs_options?.exclude_prefixes,
);
const summary = computed(() => {
  const count = included.value?.length;
  const omitted = excluded.value?.length;
  return [
    count && t(query.value ? "common.tableCount" : "common.pathCount", count),
    omitted && t("common.excludedCount", omitted),
  ]
    .filter(Boolean)
    .join(" · ");
});
</script>

<template>
  <div class="source">
    <span v-if="type" class="source-icon" :class="{ storage: !query }" :title="type">
      <Database v-if="query" :size="18" aria-hidden="true" />
      <HardDrive v-else :size="18" aria-hidden="true" />
    </span>
    <div class="min-w-0">
      <a v-if="source" :href="url" target="_blank" rel="noopener" class="source-link" :title="source">
        <span><SourceName :value="source" /></span>
        <ArrowUpRight aria-hidden="true" :size="13" />
      </a>
      <strong v-else class="wrap-anywhere">{{ row.id || "—" }}</strong>
      <a
        v-if="row.project"
        class="compact-project truncate"
        :title="row.project"
        :href="projectLink(row.project)"
        target="_blank"
        rel="noopener"
        >{{ row.project }}</a
      >
      <details v-if="summary" class="scope">
        <summary>
          <span class="source-type">{{ type }} · </span>
          <span class="scope-count">{{ summary }} <ChevronDown :size="13" aria-hidden="true" /></span>
        </summary>
        <div class="scope-items">
          <template v-for="(items, title) in { included, excluded }" :key="title">
            <template v-if="items?.length">
              <strong>{{ t(`common.${title}`) }}</strong>
              <ul>
                <li v-for="item in items" :key="item">
                  <a v-if="query" :href="bigqueryLink(row.project, source, item)" target="_blank" rel="noopener">{{
                    item
                  }}</a>
                  <template v-else>{{ item }}</template>
                </li>
              </ul>
            </template>
          </template>
        </div>
      </details>
      <span v-else class="source-type">{{ type }}</span>
    </div>
  </div>
</template>

<style scoped>
.source {
  display: flex;
  align-items: flex-start;
  gap: 0.625rem;
}
.source-icon {
  display: grid;
  place-items: center;
  width: 2.125rem;
  height: 2.125rem;
  flex-shrink: 0;
  margin-top: 0.125rem;
  border-radius: 0.625rem;
  background: var(--ui-subtle);
  color: var(--ui-primary);
}
.source-icon.storage {
  background: color-mix(in srgb, var(--ui-success-bg) 55%, var(--ui-surface));
  color: var(--ui-success);
}
.source > div > .source-type {
  display: block;
}
.source-link {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  width: fit-content;
  max-width: 100%;
  font-size: 0.9375rem;
  font-weight: 650;
  line-height: 1.4;
}
.source-link span {
  display: -webkit-box;
  -webkit-box-orient: vertical;
  -webkit-line-clamp: 2;
  overflow-wrap: anywhere;
  overflow: hidden;
}
.source-link svg {
  flex-shrink: 0;
  color: var(--ui-muted);
}
.source-type,
.scope,
.compact-project {
  font-size: var(--ui-text-xs);
  color: var(--ui-muted);
}
.compact-project {
  display: none;
}
.scope summary {
  list-style: none;
  cursor: pointer;
}
.scope summary::-webkit-details-marker {
  display: none;
}
.scope-count {
  color: var(--ui-primary);
  font-weight: 600;
}
.scope-count svg {
  display: inline;
  vertical-align: middle;
}
.scope[open] svg {
  transform: rotate(180deg);
}
.scope-items {
  max-height: 10rem;
  overflow: auto;
  padding-block: var(--ui-space-2);
  overflow-wrap: anywhere;
}
@container backups (max-width: 43rem) {
  .compact-project {
    display: block;
  }
  .source-type {
    position: absolute;
    width: 1px;
    height: 1px;
    overflow: hidden;
    white-space: nowrap;
    clip-path: inset(50%);
  }
  .source {
    gap: var(--ui-space-2);
  }
  .source-icon {
    width: 2rem;
    height: 2rem;
  }
}
@container backups (max-width: 20rem) {
  .source-icon {
    display: none;
  }
}
</style>
