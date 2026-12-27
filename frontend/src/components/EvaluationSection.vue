<script setup lang="ts">
import { UiButton, UiProgress } from "@company/ui";
import { Info, RefreshCw, TriangleAlert } from "@lucide/vue";
import { ref, useId } from "vue";

const props = defineProps<{
  title: string;
  request: { loading: boolean; error: string; retry: () => void };
  progress: string;
  retryLabel: string;
  empty: string;
}>();
const heading = useId();
const titleElement = ref<HTMLElement>();
function focusHeading() {
  titleElement.value?.focus({ preventScroll: true });
  titleElement.value?.scrollIntoView?.({ block: "start", inline: "nearest" });
}
function retry() {
  focusHeading();
  props.request.retry();
}
defineExpose({ focusHeading });
</script>

<template>
  <section :aria-labelledby="heading" :aria-busy="request.loading || undefined">
    <header>
      <h3 :id="heading" ref="titleElement" tabindex="-1">
        <span aria-hidden="true"><slot name="icon" /></span>{{ title }}
      </h3>
      <slot v-if="!request.loading && !request.error && !empty" name="action" />
    </header>
    <div v-if="request.loading" class="loading">
      <span>{{ progress }}…</span>
      <UiProgress :label="progress" />
    </div>
    <div v-else-if="request.error" class="notice error">
      <TriangleAlert :size="17" aria-hidden="true" />
      <p role="alert">{{ request.error }}</p>
      <UiButton variant="outline" size="sm" @click="retry"> <RefreshCw aria-hidden="true" />{{ retryLabel }} </UiButton>
    </div>
    <div v-else-if="empty" class="notice" role="status">
      <Info :size="17" aria-hidden="true" />
      <p>{{ empty }}</p>
    </div>
    <slot v-else />
  </section>
</template>

<style scoped>
section {
  min-width: 0;
}
header,
h3 {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
header {
  flex-wrap: wrap;
  justify-content: space-between;
  min-height: 2rem;
  margin-bottom: var(--ui-space-2);
}
h3 {
  scroll-margin-block-start: 1.25rem;
}
h3 :deep(svg) {
  width: 1.125rem;
  height: 1.125rem;
  color: var(--ui-primary);
}
header :deep(.ui-checkbox) {
  align-items: center;
  font-size: 0.8125rem;
  cursor: pointer;
  min-height: 2rem;
}
.notice,
.loading {
  display: grid;
  align-items: start;
  gap: var(--ui-space-2);
  background: var(--ui-subtle);
  color: var(--ui-muted);
  border-radius: var(--ui-radius);
  padding: 0.875rem 1rem;
}
.notice {
  grid-template-columns: auto minmax(0, 1fr);
}
.notice > svg {
  margin-top: 0.125rem;
}
.error {
  color: var(--ui-danger);
  background: var(--ui-danger-bg);
}
.notice button {
  grid-column: 2;
  justify-self: start;
}
</style>
