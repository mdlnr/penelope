<script setup lang="ts">
import { backupSchedule, formatDays } from "@/helpers/backups";
import { t } from "@/i18n";
import { type Backup, BackupStrategy } from "@/models/api";
import { computed } from "vue";

const props = defineProps<{ backup: Backup }>();
const retention = computed(() =>
  props.backup.strategy === BackupStrategy.MIRROR
    ? props.backup.mirror_options?.lifetime_in_days
    : props.backup.snapshot_options?.lifetime_in_days,
);
</script>

<template>
  <dl class="summary grid text-muted-foreground grid-cols-2 min-[32rem]:grid-cols-4 rounded-panel bg-subtle">
    <div>
      <dt>{{ t("common.schedule") }}</dt>
      <dd>{{ backupSchedule(backup) }}</dd>
    </div>
    <div>
      <dt>{{ t("common.retention") }}</dt>
      <dd>{{ retention ? formatDays(retention) : t("common.indefinite") }}</dd>
    </div>
    <div>
      <dt :title="t('common.rpo')">RPO</dt>
      <dd>{{ backup.recovery_point_objective ? `${backup.recovery_point_objective} h` : "—" }}</dd>
    </div>
    <div>
      <dt :title="t('common.rto')">RTO</dt>
      <dd>{{ backup.recovery_time_objective ? `${backup.recovery_time_objective} min` : "—" }}</dd>
    </div>
  </dl>
</template>

<style scoped>
.summary > div {
  padding: 0.75rem 1rem;
}
.summary dt {
  font-size: var(--ui-text-xs);
}
.summary dd {
  font-size: var(--ui-text-md);
  font-weight: 650;
  color: var(--ui-ink);
}
</style>
