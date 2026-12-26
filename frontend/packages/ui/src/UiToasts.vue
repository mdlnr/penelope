<script setup lang="ts">
import { CircleAlert, CircleCheck, Info, TriangleAlert, X } from "@lucide/vue";
import { ToastClose, ToastDescription, ToastProvider, ToastRoot, ToastViewport } from "reka-ui";

import UiButton from "./UiButton.vue";
import type { ToastMessage } from "./types";

defineProps<{ messages: readonly ToastMessage[] }>();
const emit = defineEmits<{ dismiss: [id: string] }>();
const icons = { neutral: Info, info: Info, success: CircleCheck, warning: TriangleAlert, danger: CircleAlert };
</script>

<template>
  <ToastProvider>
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
        <UiButton size="icon" variant="ghost" aria-label="Dismiss notification"><X aria-hidden="true" /></UiButton>
      </ToastClose>
    </ToastRoot>
    <ToastViewport class="ui-toasts" />
  </ToastProvider>
</template>
