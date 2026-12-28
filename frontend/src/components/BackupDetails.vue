<script setup lang="ts">
import BackupSummary from "@/components/BackupSummary.vue";
import {
  bigqueryLink,
  canScheduleCleanup,
  cloudStorageLink,
  formatBackupTime,
  nativeDatasetName,
  projectLink,
  sourceName,
  supportsTrashcan,
} from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupType, TrashcanCleanupStatus } from "@/models/api";
import { usePrincipalStore } from "@/stores";
import { UiButton } from "@company/ui";
import { ArrowUpRight, Database, HardDrive, Trash2 } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ backup: Backup }>();
const principal = usePrincipalStore();
const dataset = computed(() => nativeDatasetName(props.backup));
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
        tables: props.backup.bigquery_options?.table,
        excludedTables: props.backup.bigquery_options?.excluded_tables,
      }
    : {
        includedPrefixes: props.backup.gcs_options?.include_prefixes,
        excludedPrefixes: props.backup.gcs_options?.exclude_prefixes,
      },
);
const cleanupLabels = computed<Record<TrashcanCleanupStatus, string>>(() => ({
  [TrashcanCleanupStatus.NOOP]: t("cleanup.none"),
  [TrashcanCleanupStatus.ERROR]: t("cleanup.failed"),
  [TrashcanCleanupStatus.SCHEDULED]: t("cleanup.scheduled"),
  [TrashcanCleanupStatus.IN_PROGRESS]: t("cleanup.working"),
}));
const canClean = computed(
  () => canScheduleCleanup(props.backup) && principal.principal.ownsProject(props.backup.project),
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
          <HardDrive v-else :size="17" aria-hidden="true" /> {{ t("common.source") }}
        </h3>
        <dl class="properties">
          <dt>{{ t("common.project") }}</dt>
          <dd>
            <a v-if="backup.project" :href="projectLink(backup.project)" target="_blank" rel="noopener">
              {{ backup.project }}<ArrowUpRight aria-hidden="true" />
            </a>
            <template v-else>—</template>
          </dd>
          <dt>{{ isQuery ? t("details.dataset") : t("details.bucket") }}</dt>
          <dd>
            <a v-if="source" :href="sourceLink" target="_blank" rel="noopener">
              {{ source }}<ArrowUpRight aria-hidden="true" />
            </a>
            <template v-else>—</template>
          </dd>
          <template
            v-if="isQuery ? !backup.bigquery_options?.table?.length : !backup.gcs_options?.include_prefixes?.length"
          >
            <dt>{{ isQuery ? t("details.tables") : t("details.paths") }}</dt>
            <dd>{{ isQuery ? t("common.allTables") : t("common.allPaths") }}</dd>
          </template>
          <template v-for="(items, title) in lists" :key="title">
            <template v-if="items?.length">
              <dt>{{ t(`details.${title}`) }}</dt>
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
          <dt>{{ t("common.owner") }}</dt>
          <dd>{{ backup.data_owner || "—" }}</dd>
          <dt>{{ t("common.availability") }}</dt>
          <dd>{{ backup.data_availability_class || "—" }}</dd>
        </dl>
      </section>
      <section>
        <h3>
          <Database v-if="native" :size="17" aria-hidden="true" />
          <HardDrive v-else :size="17" aria-hidden="true" /> {{ t("common.destination") }}
        </h3>
        <dl class="properties">
          <template v-if="backup.sink_project">
            <dt>{{ t("common.project") }}</dt>
            <dd>
              <a :href="projectLink(backup.sink_project)" target="_blank" rel="noopener">
                {{ backup.sink_project }}<ArrowUpRight aria-hidden="true" />
              </a>
            </dd>
          </template>
          <template v-if="native">
            <dt>{{ t("details.storage") }}</dt>
            <dd>{{ t("details.native") }}</dd>
            <dt>{{ t("details.region") }}</dt>
            <dd>{{ t("details.sourceLocation") }}</dd>
            <dt>{{ t("details.dataset") }}</dt>
            <dd>
              <a
                v-if="backup.sink_project && dataset"
                :href="bigqueryLink(backup.sink_project, dataset)"
                target="_blank"
                rel="noopener"
              >
                {{ dataset }}<ArrowUpRight aria-hidden="true" />
              </a>
              <template v-else>{{ dataset || "—" }}</template>
            </dd>
          </template>
          <template v-else>
            <dt>{{ t("details.bucket") }}</dt>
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
            <dt>{{ t("details.region") }}</dt>
            <dd>{{ backup.target?.region || "—" }}</dd>
            <template v-if="backup.target?.dual_region">
              <dt>{{ t("details.secondary") }}</dt>
              <dd>{{ backup.target.dual_region }}</dd>
            </template>
            <dt>{{ t("details.storageClass") }}</dt>
            <dd>{{ backup.target?.storage_class || "—" }}</dd>
            <dt>{{ t("details.archive") }}</dt>
            <dd>
              {{
                backup.target?.archive_ttm ? t("common.afterDays", backup.target.archive_ttm) : t("details.disabled")
              }}
            </dd>
          </template>
        </dl>
      </section>
    </div>

    <dl class="grid gap-3 border-t border-border pt-3 min-[32rem]:grid-cols-2 md:grid-cols-3">
      <div>
        <dt>{{ t("common.created") }}</dt>
        <dd>
          <time :datetime="backup.created" :title="backup.created">{{ formatBackupTime(backup.created) }}</time>
        </dd>
      </div>
      <div>
        <dt>{{ t("details.updated") }}</dt>
        <dd>
          <time :datetime="backup.updated" :title="backup.updated">{{ formatBackupTime(backup.updated) }}</time>
        </dd>
      </div>
      <div v-if="backup.snapshot_options?.last_scheduled">
        <dt>{{ t("details.scheduled") }}</dt>
        <dd>{{ formatBackupTime(backup.snapshot_options.last_scheduled) }}</dd>
      </div>
    </dl>

    <section
      v-if="supportsTrashcan(backup)"
      class="flex flex-wrap items-center justify-between gap-3 border-t border-border pt-3"
    >
      <div class="min-w-0">
        <h3>{{ t("cleanup.title") }}</h3>
        <p class="text-muted-foreground">
          {{ backup.trashcan_cleanup_status ? cleanupLabels[backup.trashcan_cleanup_status] : t("cleanup.unknown") }}
        </p>
        <p v-if="backup.trashcan_cleanup_status === TrashcanCleanupStatus.ERROR" class="text-destructive">
          {{ backup.trashcan_cleanup_error_message }}
        </p>
        <p v-if="backup.trashcan_cleanup_last_scheduled_time" class="text-muted-foreground">
          {{ t("details.lastScheduled", { date: formatBackupTime(backup.trashcan_cleanup_last_scheduled_time) }) }}
        </p>
      </div>
      <UiButton v-if="canClean" size="sm" variant="outline" class="text-destructive" @click="$emit('cleanup')">
        <Trash2 aria-hidden="true" /> {{ t("cleanup.button") }}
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
  grid-template-columns: fit-content(48%) minmax(0, 1fr);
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
