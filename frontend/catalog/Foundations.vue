<script setup lang="ts">
import { type ToastMessage, type Tone, UiButton, UiToasts } from "@company/ui";
import { Copy } from "@lucide/vue";
import { ref } from "vue";

import Brand from "./Brand.vue";

defineProps<{ tokensOnly?: boolean }>();
const tokens = ["primary", "ink", "muted", "surface", "canvas", "border", "info", "success", "warning", "danger"];
const messages = ref<ToastMessage[]>([]);
let nextId = 0;
function notify(message: string, tone: Tone = "success") {
  messages.value.push({ id: String(++nextId), message, tone });
}
async function copy(value: string) {
  try {
    await navigator.clipboard.writeText(value);
    notify("Copied " + value);
  } catch {
    notify("Select the token text to copy it manually.", "info");
  }
}
</script>
<template>
  <Brand v-if="!tokensOnly" @copy="copy" />
  <div v-else class="grid">
    <div v-for="token in tokens" :key="token" class="swatch row">
      <span :style="{ background: 'var(--ui-' + token + ')' }"></span>
      <code>var(--ui-{{ token }})</code>
      <UiButton
        variant="ghost"
        size="icon"
        class="push"
        :aria-label="'Copy ' + token"
        @click="copy('var(--ui-' + token + ')')"
      >
        <Copy aria-hidden="true" />
      </UiButton>
    </div>
  </div>
  <UiToasts :messages="messages" @dismiss="messages = messages.filter((item) => item.id !== $event)" />
</template>
<style scoped>
.push {
  margin-left: auto;
}
code {
  font: var(--ui-text-xs) var(--ui-mono);
  color: var(--ui-muted);
}
.row {
  display: flex;
  align-items: center;
  flex-wrap: wrap;
  gap: 10px;
}
.grid {
  display: grid;
  gap: 20px;
  grid-template-columns: repeat(auto-fit, minmax(min(100%, 440px), 1fr));
  margin-bottom: 48px;
}
.swatch {
  padding: 12px 16px;
  background: var(--ui-surface);
  border: 1px solid var(--ui-border);
  border-radius: var(--ui-radius);
}
.swatch span {
  width: 36px;
  height: 36px;
  border-radius: var(--ui-radius-sm);
  border: 1px solid var(--ui-border);
}
</style>
