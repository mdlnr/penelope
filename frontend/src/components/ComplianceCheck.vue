<script setup lang="ts">
import { type Backup, BackupStatus, DefaultService } from "@/models/api";
import { UiBadge, UiProgress } from "@company/ui";

import { useBackupPreview } from "./useBackupPreview";

const props = defineProps<{ backup?: Backup }>();
const { result, loading } = useBackupPreview(
  () => (props.backup?.status === BackupStatus.BACKUP_DELETED ? undefined : props.backup),
  DefaultService.postBackupsCompliance,
  "Could not check backup compliance.",
);
</script>

<template>
  <section v-if="loading || result?.checks?.length">
    <h3 class="font-semibold">Compliance checks</h3>
    <UiProgress v-if="loading" label="Checking compliance" />
    <ul class="divide-y divide-border">
      <li v-for="(check, idx) in result?.checks" :key="idx" class="flex items-start justify-between gap-3 py-3">
        <div>
          {{ check.description }}
          <p class="text-muted-foreground">{{ check.details }}</p>
        </div>
        <UiBadge :tone="check.passed ? 'success' : 'danger'">{{ check.passed ? "Passed" : "Failed" }}</UiBadge>
      </li>
    </ul>
  </section>
</template>
