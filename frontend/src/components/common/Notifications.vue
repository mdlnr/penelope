<script setup lang="ts">
import { truncate } from "@/helpers/filters";
import { useNotificationsStore } from "@/stores";
import { type ToastMessage, type Tone, UiToasts } from "@company/ui";
import { computed } from "vue";

const store = useNotificationsStore();
const tones: Record<string, Tone> = { error: "danger", warning: "warning", success: "success", info: "info" };
const messages = computed<ToastMessage[]>(() =>
  store.notifications.map(({ id, message, color, timeout }) => ({
    id,
    message: truncate(message, 1024, "..."),
    tone: tones[color] ?? "neutral",
    duration: timeout,
  })),
);
</script>

<template>
  <UiToasts :messages="messages" @dismiss="store.removeNotification" />
</template>
