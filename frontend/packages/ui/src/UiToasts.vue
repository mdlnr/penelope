<script setup lang="ts">
import { CircleAlert, CircleCheck, Info, TriangleAlert, X } from "@lucide/vue";
import { ToastClose, ToastDescription, ToastProvider, ToastRoot, ToastViewport } from "reka-ui";

import UiButton from "./UiButton.vue";
import { useUiLocale } from "./i18n/useUiLocale";
import type { ToastMessage } from "./types";

const { messages: copy } = useUiLocale();

defineProps<{ messages: readonly ToastMessage[] }>();
const emit = defineEmits<{ dismiss: [id: string] }>();
const icons = { neutral: Info, info: Info, success: CircleCheck, warning: TriangleAlert, danger: CircleAlert };
</script>

<template>
  <ToastProvider :label="copy.toast.label">
    <ToastRoot
      v-for="message in messages"
      :key="message.id"
      class="ui-toast ui-tone"
      :data-tone="message.tone ?? 'neutral'"
      :duration="message.duration"
      @update:open="!$event && emit('dismiss', message.id)"
    >
      <component :is="icons[message.tone ?? 'neutral']" :size="18" aria-hidden="true" />
      <ToastDescription>{{ message.message }}</ToastDescription>
      <ToastClose as-child>
        <UiButton size="icon" variant="ghost" :aria-label="copy.toast.dismiss"><X aria-hidden="true" /></UiButton>
      </ToastClose>
    </ToastRoot>
    <ToastViewport :label="copy.toast.viewport" class="ui-toasts" />
  </ToastProvider>
</template>
