<script setup lang="ts">
import { t } from "@/i18n";
import { UiButton, UiDialog } from "@company/ui";

defineProps<{
  title: string;
  message: string;
  confirmLabel: string;
  cancelLabel?: string;
  loading?: boolean;
  error?: string;
}>();
const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ confirm: [] }>();
</script>

<template>
  <UiDialog v-model="open" :title="title" :description="message" size="sm" :persistent="loading">
    <template v-if="error || $slots.default" #default>
      <slot />
      <p v-if="error" role="alert" class="wrap-anywhere text-destructive">{{ error }}</p>
    </template>
    <template #footer>
      <UiButton variant="outline" :disabled="loading" @click="open = false">{{
        cancelLabel ?? t("common.cancel")
      }}</UiButton>
      <UiButton variant="danger" :loading="loading" @click="emit('confirm')">{{ confirmLabel }}</UiButton>
    </template>
  </UiDialog>
</template>
