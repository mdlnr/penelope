<script setup lang="ts">
import { copyToClipboard } from "@/helpers/clipboard";
import { t } from "@/i18n";
import { Check, Copy, TriangleAlert } from "@lucide/vue";
import { onBeforeUnmount, ref } from "vue";

const props = defineProps<{ value: string; label: string; compact?: boolean }>();
const notice = ref("");
const failed = ref(false);
let timeout: ReturnType<typeof setTimeout>;
onBeforeUnmount(() => clearTimeout(timeout));

function copy() {
  copyToClipboard(props.value, (result) => {
    failed.value = result.color === "error";
    notice.value = failed.value ? t("copy.manually") : t("copy.done");
    clearTimeout(timeout);
    timeout = setTimeout(() => (notice.value = ""), 2500);
  });
}
</script>

<template>
  <div class="identifier" :class="{ compact, failed }">
    <code :title="label + ' · ' + value">{{ value }}</code>
    <button
      type="button"
      :title="t('copy.label', { label })"
      :aria-label="t('copy.withValue', { label, value })"
      @click="copy"
    >
      <Copy v-if="!notice" :size="14" aria-hidden="true" />
      <TriangleAlert v-else-if="failed" :size="14" aria-hidden="true" />
      <Check v-else :size="14" aria-hidden="true" />
    </button>
    <span v-if="notice" role="status">{{ notice }}</span>
  </div>
</template>

<style scoped>
.identifier {
  display: flex;
  align-items: center;
  gap: 0.25rem;
  min-width: 0;
  font-size: var(--ui-text-xs);
  line-height: 1.4;
}
code {
  min-width: 0;
  overflow-wrap: anywhere;
  user-select: all;
}
.compact code {
  white-space: nowrap;
  text-overflow: ellipsis;
  overflow: hidden;
  color: var(--ui-muted);
}
button {
  display: grid;
  place-items: center;
  flex: none;
  width: 1.625rem;
  height: 1.625rem;
  color: var(--ui-muted);
  border-radius: var(--ui-radius);
  cursor: pointer;
}
button:hover {
  color: var(--ui-primary);
  background: var(--ui-info-bg);
}
[role="status"] {
  flex: none;
  color: var(--ui-success);
  font-weight: 600;
}
.failed [role="status"] {
  color: var(--ui-danger);
}
</style>
