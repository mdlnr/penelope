<script setup lang="ts">
import type { BackupDraft } from "@/helpers/backupForm";
import { UiInput } from "@company/ui";
import { Timer } from "@lucide/vue";

const draft = defineModel<BackupDraft>({ required: true });
</script>

<template>
  <section class="objectives grid gap-4 mt-1 min-w-0">
    <h3><Timer aria-hidden="true" /> Recovery objectives</h3>
    <div class="grid grid-cols-2 items-start gap-3">
      <UiInput
        label="RPO (hours)"
        type="number"
        min="1"
        required
        hint="How much recent work can you lose?"
        help="The recovery point objective (RPO) is how far back you can afford to go. Enter 4 if you can lose up to 4 hours of changes. Set the schedule separately."
        v-model="draft.recovery_point_objective"
      />
      <UiInput
        label="RTO (minutes)"
        type="number"
        min="1"
        required
        hint="How soon must data be usable again?"
        help="The recovery time objective (RTO) is your target time to restore service after an outage. Enter 60 for one hour. Restores still need to be started manually."
        v-model="draft.recovery_time_objective"
      />
    </div>
  </section>
</template>
