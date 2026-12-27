<script setup lang="ts">
import type { ComplianceSummary } from "@/helpers/evaluation";
import { t } from "@/i18n";
import { UiBadge } from "@company/ui";
import { ChevronDown } from "@lucide/vue";
import { computed } from "vue";

const props = defineProps<{ summary: ComplianceSummary; issuesOnly: boolean }>();
const visible = computed(() =>
  props.issuesOnly ? props.summary.rows.slice(0, props.summary.issues) : props.summary.rows,
);
const tones = { passed: "success", failed: "danger", unknown: "warning" } as const;
</script>

<template>
  <ul class="checks">
    <li v-for="check in visible" :key="check.index">
      <details v-if="check.details || check.field" :open="check.status !== 'passed'">
        <summary>
          <ChevronDown :size="16" aria-hidden="true" />
          <span>{{ check.title }}</span>
          <UiBadge :tone="tones[check.status]">{{ t(`checks.${check.status}`) }}</UiBadge>
        </summary>
        <div class="explanation">
          <p v-if="check.details">{{ check.details }}</p>
          <p v-if="check.field">
            {{ t("checks.applies", { field: check.field }) }}
          </p>
        </div>
      </details>
      <div v-else class="simple">
        <span>{{ check.title }}</span>
        <UiBadge :tone="tones[check.status]">{{ t(`checks.${check.status}`) }}</UiBadge>
      </div>
    </li>
  </ul>
</template>

<style scoped>
.checks li {
  border-top: 1px solid var(--ui-border);
}
summary,
.simple {
  font-weight: 600;
  display: flex;
  align-items: flex-start;
  gap: 0.5rem;
  padding-block: 0.6875rem;
}
summary {
  list-style: none;
  cursor: pointer;
}
summary::-webkit-details-marker {
  display: none;
}
summary svg {
  margin-top: 0.1875rem;
  color: var(--ui-muted);
  flex-shrink: 0;
  transform: rotate(-90deg);
}
details[open] svg {
  transform: none;
}
summary:hover,
summary:hover svg {
  color: var(--ui-primary);
}
.simple,
.explanation {
  padding-inline-start: 1.5rem;
}
.explanation {
  color: var(--ui-muted);
  font-size: 0.8125rem;
  padding-bottom: 0.75rem;
  margin-top: -0.375rem;
  white-space: pre-line;
}
.explanation p + p {
  margin-top: 0.25rem;
}
.ui-badge {
  flex-shrink: 0;
  margin-left: auto;
}
</style>
