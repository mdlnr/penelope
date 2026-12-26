<script setup lang="ts">
import ComplianceCheck from "@/components/ComplianceCheck.vue";
import PricePrediction from "@/components/PricePrediction.vue";
import { backupDraft, createPayload } from "@/helpers/backupForm";
import { bigqueryLink, cloudStorageLink, projectLink, sourceName, statusLabels, statusTones } from "@/helpers/backups";
import { type Backup, BackupType, TrashcanCleanupStatus } from "@/models/api";
import { UiBadge, UiButton, UiCard } from "@company/ui";
import { Trash2 } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ backup: Backup }>();
const emit = defineEmits<{ cleanup: [] }>();
const isQuery = computed(() => props.backup.type === BackupType.BIG_QUERY);
const cleanupLabels = {
  [TrashcanCleanupStatus.NOOP]: "No cleanup scheduled",
  [TrashcanCleanupStatus.ERROR]: "Error",
  [TrashcanCleanupStatus.SCHEDULED]: "Scheduled",
};
const preview = computed(() => ({ ...createPayload(backupDraft(props.backup)), status: props.backup.status }));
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
</script>

<template>
  <div class="grid md:grid-cols-2 gap-4">
    <UiCard>
      <template #header><h3 class="font-semibold">Source</h3></template>
      <dl>
        <dt>Type</dt>
        <dd>{{ isQuery ? "BigQuery" : "Cloud Storage" }}</dd>
        <dt>Project</dt>
        <dd>
          <a :href="projectLink(backup.project)" target="_blank" rel="noopener">{{ backup.project }}</a>
        </dd>
        <dt>{{ isQuery ? "Dataset" : "Bucket" }}</dt>
        <dd>
          <a
            target="_blank"
            rel="noopener"
            :href="
              isQuery
                ? bigqueryLink(backup.project, sourceName(backup))
                : cloudStorageLink(backup.project, sourceName(backup))
            "
          >
            {{ sourceName(backup) }}
          </a>
        </dd>
        <template v-if="isQuery">
          <dt>Native table snapshots</dt>
          <dd>{{ backup.bigquery_options?.use_native_table_snapshots ? "Yes" : "No" }}</dd>
        </template>
        <template v-for="(items, title) in lists" :key="title">
          <template v-if="items?.length">
            <dt>{{ title }}</dt>
            <dd>
              <ul>
                <li v-for="item in items" :key="item">
                  <a
                    v-if="isQuery"
                    :href="bigqueryLink(backup.project, sourceName(backup), item)"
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
        <dt>RPO (hours)</dt>
        <dd>{{ backup.recovery_point_objective ?? "—" }}</dd>
        <dt>RTO (minutes)</dt>
        <dd>{{ backup.recovery_time_objective ?? "—" }}</dd>
      </dl>
    </UiCard>
    <UiCard>
      <template #header><h3 class="font-semibold">Target</h3></template>
      <p v-if="backup.bigquery_options?.use_native_table_snapshots">
        Native BigQuery table snapshots do not use a Cloud Storage bucket.
      </p>
      <dl v-else>
        <dt>Sink project</dt>
        <dd>
          <a :href="projectLink(backup.sink_project)" target="_blank" rel="noopener">{{ backup.sink_project }}</a>
        </dd>
        <dt>Sink bucket</dt>
        <dd>
          <a :href="cloudStorageLink(backup.sink_project, backup.sink)" target="_blank" rel="noopener">{{
            backup.sink
          }}</a>
        </dd>
        <dt>Storage region</dt>
        <dd>{{ backup.target?.region }}</dd>
        <template v-if="backup.target?.dual_region"
          ><dt>Secondary region</dt>
          <dd>{{ backup.target.dual_region }}</dd></template
        >
        <dt>Storage class</dt>
        <dd>{{ backup.target?.storage_class }}</dd>
        <dt>Archive transition (days)</dt>
        <dd>{{ backup.target?.archive_ttm ?? 0 }}</dd>
      </dl>
    </UiCard>
    <UiCard>
      <template #header>
        <h3 class="font-semibold">Details</h3>
        <UiBadge v-if="backup.status" :tone="statusTones[backup.status]" dot>{{ statusLabels[backup.status] }}</UiBadge>
      </template>
      <dl>
        <dt>Description</dt>
        <dd>{{ backup.description || "—" }}</dd>
        <dt>Strategy</dt>
        <dd>{{ backup.strategy }}</dd>
        <template v-if="backup.snapshot_options?.frequency_in_hours !== undefined">
          <dt>Snapshot frequency</dt>
          <dd>{{ backup.snapshot_options.frequency_in_hours }} h</dd>
        </template>
        <template v-if="backup.snapshot_options?.lifetime_in_days">
          <dt>Snapshot lifetime</dt>
          <dd>{{ backup.snapshot_options.lifetime_in_days }} days</dd>
        </template>
        <template v-if="backup.snapshot_options?.last_scheduled">
          <dt>Last scheduled</dt>
          <dd>{{ backup.snapshot_options.last_scheduled }}</dd>
        </template>
        <template v-if="backup.mirror_options?.lifetime_in_days">
          <dt>Mirror lifetime</dt>
          <dd>{{ backup.mirror_options.lifetime_in_days }} days</dd>
        </template>
        <dt>Created</dt>
        <dd>{{ backup.created }}</dd>
        <dt>Updated</dt>
        <dd>{{ backup.updated }}</dd>
      </dl>
    </UiCard>
    <UiCard>
      <template #header><h3 class="font-semibold">Trashcan cleanup</h3></template>
      <dl>
        <dt>Status</dt>
        <dd>{{ backup.trashcan_cleanup_status ? cleanupLabels[backup.trashcan_cleanup_status] : "Unknown" }}</dd>
        <template v-if="backup.trashcan_cleanup_status === TrashcanCleanupStatus.ERROR">
          <dt>Error message</dt>
          <dd>{{ backup.trashcan_cleanup_error_message?.split(":").pop() }}</dd>
        </template>
        <template v-if="backup.trashcan_cleanup_last_scheduled_time">
          <dt>Scheduled</dt>
          <dd>{{ backup.trashcan_cleanup_last_scheduled_time }}</dd>
        </template>
      </dl>
      <UiButton
        v-if="backup.trashcan_cleanup_status !== TrashcanCleanupStatus.SCHEDULED"
        variant="danger"
        size="sm"
        class="mt-4"
        @click="emit('cleanup')"
        ><Trash2 aria-hidden="true" /> Clean up trashcan</UiButton
      >
    </UiCard>
    <PricePrediction :backup="preview" />
    <ComplianceCheck :backup="preview" />
  </div>
</template>

<style scoped>
dl {
  display: grid;
  grid-template-columns: minmax(0, 2fr) minmax(0, 3fr);
  gap: var(--ui-space-2);
  overflow-wrap: anywhere;
}
dt {
  color: var(--ui-muted);
}
</style>
