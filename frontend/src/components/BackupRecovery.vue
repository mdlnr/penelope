<script setup lang="ts">
import BackupJobs from "@/components/BackupJobs.vue";
import { copyToClipboard } from "@/helpers/clipboard";
import { detectOperatingSystem } from "@/helpers/os-detection";
import { type Backup, BackupType, DefaultService } from "@/models/api";
import { useNotificationsStore } from "@/stores";
import { UiButton, UiTabs, UiTextarea } from "@company/ui";
import { Copy, Terminal } from "@lucide/vue";
import { computed, ref } from "vue";

const props = defineProps<{ backup: Backup }>();
const notifications = useNotificationsStore();
const os = ref(detectOperatingSystem());
const platforms = [
  { label: "Unix/Linux", value: "unix" },
  { label: "Windows", value: "windows" },
];
const loading = ref(false);
const actions = ref<string[]>([]);
const isStorage = computed(() => props.backup.type === BackupType.CLOUD_STORAGE);
const command = computed(() => {
  if (isStorage.value) return `gcloud transfer jobs create gs://${props.backup.sink} gs://<TARGET_BUCKET_NAME>`;
  return actions.value.map((action) => (os.value === "unix" ? action.replace(/"/g, "'") : action)).join("\n\n");
});

function loadRestore(jobId?: string) {
  if (!props.backup.id || loading.value) return;
  loading.value = true;
  actions.value = [];
  DefaultService.getRestore(props.backup.id, jobId)
    .then((response) => {
      actions.value = response.actions?.flatMap(({ action }) => (action ? [action] : [])) ?? [];
    })
    .catch(notifications.handleError)
    .finally(() => (loading.value = false));
}
</script>

<template>
  <div v-if="isStorage || backup.type === BackupType.BIG_QUERY" class="grid gap-5">
    <p class="text-muted-foreground">
      Run recovery commands with an account that has permission to restore this backup.
    </p>
    <UiTabs v-model="os" label="Command platform" :items="platforms">
      <div class="grid gap-3">
        <UiTextarea
          label="Recovery commands"
          readonly
          rows="4"
          class="font-mono"
          :model-value="command"
          :aria-busy="loading"
          :hint="isStorage ? 'Replace <TARGET_BUCKET_NAME> with your destination bucket.' : undefined"
          :placeholder="
            loading ? 'Generating commands…' : 'Choose the latest backup or a specific job to generate commands.'
          "
        />
        <div class="flex justify-end">
          <UiButton
            variant="outline"
            size="sm"
            :disabled="!command || loading"
            @click="copyToClipboard(command, notifications.addNotification)"
          >
            <Copy aria-hidden="true" /> Copy commands
          </UiButton>
        </div>
      </div>
    </UiTabs>
    <template v-if="!isStorage">
      <div class="flex flex-wrap items-center gap-3">
        <UiButton :loading="loading" :disabled="!backup.id" @click="loadRestore()">
          <Terminal v-if="!loading" aria-hidden="true" /> Recovery until now
        </UiButton>
        <p class="text-muted-foreground flex-1 min-w-48">
          Use the latest backup or select a successful job below to exclude later changes.
        </p>
      </div>
      <BackupJobs :backup="backup" recoverable :restoring="loading" @restore="loadRestore" />
    </template>
  </div>
  <p v-else>Recovery is unavailable for this backup type.</p>
</template>
