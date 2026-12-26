<script setup lang="ts">
import { UiButton, UiDialog } from "@company/ui";

defineProps<{ title: string; message: string; confirmLabel: string; loading?: boolean }>();
const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ confirm: [] }>();
</script>

<template>
  <UiDialog v-model="open" :title="title" :description="message" size="sm" :persistent="loading">
    <template #footer>
      <UiButton variant="outline" :disabled="loading" @click="open = false">Cancel</UiButton>
      <UiButton variant="danger" :loading="loading" @click="emit('confirm')">{{ confirmLabel }}</UiButton>
    </template>
  </UiDialog>
</template>
