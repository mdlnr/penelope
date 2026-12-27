<script setup lang="ts">
import BackupSummary from "@/components/BackupSummary.vue";
import {
  bigqueryLink,
  cloudStorageLink,
  formatBackupTime,
  formatDays,
  isDeleted,
  projectLink,
  sourceName,
} from "@/helpers/backups";
import { type Backup, BackupType, TrashcanCleanupStatus } from "@/models/api";
import { UiButton } from "@company/ui";
import { ArrowUpRight, Database, HardDrive, Trash2 } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ backup: Backup }>();
const isQuery = computed(() => props.backup.type === BackupType.BIG_QUERY);
const native = computed(() => props.backup.bigquery_options?.use_native_table_snapshots);
const source = computed(() => sourceName(props.backup));
const sourceLink = computed(() =>
  isQuery.value
    ? bigqueryLink(props.backup.project, source.value)
    : cloudStorageLink(props.backup.project, source.value),
);
const lists = computed(() =>
  isQuery.value
    ? {
        Tables: props.backup.bigquery_options?.table,
        "Excluded tables": props.backup.bigquery_options?.excluded_tables,
      }
    : {
        "Included prefixes": props.backup.gcs_options?.include_prefixes,
        "Excluded prefixes": props.backup.gcs_options?.exclude_prefixes,
      },
);
const cleanupLabels: Record<string, string> = {
  [TrashcanCleanupStatus.NOOP]: "No cleanup scheduled",
  [TrashcanCleanupStatus.ERROR]: "Cleanup failed",
  [TrashcanCleanupStatus.SCHEDULED]: "Scheduled",
  InProgress: "Cleanup in progress",
};
const canClean = computed(
  () =>
    !isDeleted(props.backup) &&
    (props.backup.trashcan_cleanup_status === TrashcanCleanupStatus.NOOP ||
      props.backup.trashcan_cleanup_status === TrashcanCleanupStatus.ERROR),
);
defineEmits<{ cleanup: [] }>();
</script>

<template>
  <div class="grid gap-4 wrap-anywhere">
    <p v-if="backup.description" class="whitespace-pre-line">{{ backup.description }}</p>
    <BackupSummary :backup="backup" />

    <div class="grid gap-5 md:grid-cols-2 md:gap-10">
      <section>
        <h3>
          <Database v-if="isQuery" :size="17" aria-hidden="true" />
          <HardDrive v-else :size="17" aria-hidden="true" /> Source
        </h3>
        <dl class="properties">
          <dt>Project</dt>
          <dd>
            <a v-if="backup.project" :href="projectLink(backup.project)" target="_blank" rel="noopener">
              {{ backup.project }}<ArrowUpRight aria-hidden="true" />
            </a>
            <template v-else>—</template>
          </dd>
          <dt>{{ isQuery ? "Dataset" : "Bucket" }}</dt>
          <dd>
            <a v-if="source" :href="sourceLink" target="_blank" rel="noopener">
              {{ source }}<ArrowUpRight aria-hidden="true" />
            </a>
            <template v-else>—</template>
          </dd>
          <template
            v-if="isQuery ? !backup.bigquery_options?.table?.length : !backup.gcs_options?.include_prefixes?.length"
          >
            <dt>{{ isQuery ? "Tables" : "Paths" }}</dt>
            <dd>{{ isQuery ? "All tables" : "All paths" }}</dd>
          </template>
          <template v-for="(items, title) in lists" :key="title">
            <template v-if="items?.length">
              <dt>{{ title }}</dt>
              <dd>
                <ul class="flex flex-wrap gap-1">
                  <li v-for="item in items" :key="item" class="rounded bg-subtle px-2 text-[0.8125rem]">
                    <a
                      v-if="isQuery"
                      :href="bigqueryLink(backup.project, source, item)"
                      target="_blank"
                      rel="noopener"
                      >{{ item }}</a
                    >
                    <span v-else>{{ item }}</span>
                  </li>
                </ul>
              </dd>
            </template>
          </template>
          <dt>Data owner</dt>
          <dd>{{ backup.data_owner || "—" }}</dd>
          <dt>Availability class</dt>
          <dd>{{ backup.data_availability_class || "—" }}</dd>
        </dl>
      </section>
      <section>
        <h3>
          <Database v-if="native" :size="17" aria-hidden="true" />
          <HardDrive v-else :size="17" aria-hidden="true" /> Destination
        </h3>
        <dl class="properties">
          <template v-if="backup.sink_project">
            <dt>Project</dt>
            <dd>
              <a :href="projectLink(backup.sink_project)" target="_blank" rel="noopener">
                {{ backup.sink_project }}<ArrowUpRight aria-hidden="true" />
              </a>
            </dd>
          </template>
          <template v-if="native">
            <dt>Storage</dt>
            <dd>Native BigQuery table snapshots</dd>
            <dt>Dataset</dt>
            <dd>
              <a
                v-if="backup.sink_project && source"
                :href="bigqueryLink(backup.sink_project, source)"
                target="_blank"
                rel="noopener"
              >
                {{ source }}<ArrowUpRight aria-hidden="true" />
              </a>
              <template v-else>{{ source || "—" }}</template>
            </dd>
          </template>
          <template v-else>
            <dt>Bucket</dt>
            <dd>
              <a
                v-if="backup.sink"
                :href="cloudStorageLink(backup.sink_project, backup.sink)"
                target="_blank"
                rel="noopener"
              >
                {{ backup.sink }}<ArrowUpRight aria-hidden="true" />
              </a>
              <template v-else>—</template>
            </dd>
            <dt>Region</dt>
            <dd>{{ backup.target?.region || "—" }}</dd>
            <template v-if="backup.target?.dual_region">
              <dt>Secondary region</dt>
              <dd>{{ backup.target.dual_region }}</dd>
            </template>
            <dt>Storage class</dt>
            <dd>{{ backup.target?.storage_class || "—" }}</dd>
            <dt>Archive transition</dt>
            <dd>{{ backup.target?.archive_ttm ? `After ${formatDays(backup.target.archive_ttm)}` : "Disabled" }}</dd>
          </template>
        </dl>
      </section>
    </div>

    <dl class="grid gap-3 border-t border-border pt-3 min-[32rem]:grid-cols-2 md:grid-cols-3">
      <div>
        <dt>Created</dt>
        <dd>
          <time :datetime="backup.created" :title="backup.created">{{ formatBackupTime(backup.created) }}</time>
        </dd>
      </div>
      <div>
        <dt>Updated</dt>
        <dd>
          <time :datetime="backup.updated" :title="backup.updated">{{ formatBackupTime(backup.updated) }}</time>
        </dd>
      </div>
      <div v-if="backup.snapshot_options?.last_scheduled">
        <dt>Last scheduled</dt>
        <dd>{{ formatBackupTime(backup.snapshot_options.last_scheduled) }}</dd>
      </div>
    </dl>

    <section
      v-if="!native && backup.sink"
      class="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3"
    >
      <div class="min-w-0">
        <h3>Trashcan cleanup</h3>
        <p class="text-muted-foreground">
          {{ cleanupLabels[backup.trashcan_cleanup_status ?? ""] ?? "Status unavailable" }}
        </p>
        <p v-if="backup.trashcan_cleanup_status === TrashcanCleanupStatus.ERROR" class="text-destructive">
          {{ backup.trashcan_cleanup_error_message }}
        </p>
        <p v-if="backup.trashcan_cleanup_last_scheduled_time" class="text-muted-foreground">
          Last scheduled {{ formatBackupTime(backup.trashcan_cleanup_last_scheduled_time) }}
        </p>
      </div>
      <UiButton v-if="canClean" size="sm" variant="outline" class="text-destructive" @click="$emit('cleanup')">
        <Trash2 aria-hidden="true" /> Clean up trashcan
      </UiButton>
    </section>
  </div>
</template>

<style scoped>
h3 {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
h3 svg {
  color: var(--ui-primary);
}
dt {
  color: var(--ui-muted);
}
dd {
  font-weight: 500;
}
.properties {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 4fr);
  gap: var(--ui-space-2) var(--ui-space-3);
  margin-top: var(--ui-space-3);
}
.properties a svg {
  display: inline;
  margin-left: 0.125rem;
  width: 0.875rem;
  height: 0.875rem;
}
</style>
