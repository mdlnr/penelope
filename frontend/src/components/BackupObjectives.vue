<script setup lang="ts">
import type { BackupDraft } from "@/helpers/backupForm";
import { t } from "@/i18n";
import { UiInput } from "@company/ui";
import { Timer } from "@lucide/vue";

const draft = defineModel<BackupDraft>({ required: true });
</script>

<template>
  <section class="objectives grid gap-4 mt-1 min-w-0">
    <h3><Timer aria-hidden="true" /> {{ t("objectives.title") }}</h3>
    <div class="grid grid-cols-2 items-start gap-3">
      <UiInput
        :label="t('objectives.rpo')"
        type="number"
        min="1"
        required
        :hint="t('objectives.rpoHint')"
        :help="t('objectives.rpoHelp')"
        v-model="draft.recovery_point_objective"
      />
      <UiInput
        :label="t('objectives.rto')"
        type="number"
        min="1"
        required
        :hint="t('objectives.rtoHint')"
        :help="t('objectives.rtoHelp')"
        v-model="draft.recovery_time_objective"
      />
    </div>
  </section>
</template>
