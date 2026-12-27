<script setup lang="ts">
import { copyToClipboard } from "@/helpers/clipboard";
import { detectOperatingSystem } from "@/helpers/os-detection";
import { t } from "@/i18n";
import { UiButton, UiTextarea } from "@company/ui";
import { Check, Copy, Download, LoaderCircle, RefreshCw, Terminal, TriangleAlert } from "@lucide/vue";
import { computed, onBeforeUnmount, ref, useId, watch } from "vue";

const props = defineProps<{
  actions: string[];
  backupId?: string;
  storage?: boolean;
  loading?: boolean;
  error?: string;
}>();
defineEmits<{ retry: [] }>();
const platforms = [
  { label: "macOS / Linux", value: "unix" },
  { label: "Windows", value: "windows" },
] as const;
const platform = defineModel<"unix" | "windows">("platform", { default: () => detectOperatingSystem() });
const platformGroup = useId();
const output = ref<HTMLElement>();
const text = computed(() => {
  if (props.loading || props.error) return "";
  return props.actions.map((action) => (platform.value === "unix" ? action.replace(/"/g, "'") : action)).join("\n\n");
});
const feedback = ref("");
const failed = ref(false);
const copying = ref(false);
let revision = 0;
let timer: ReturnType<typeof setTimeout>;
function clearFeedback() {
  revision++;
  clearTimeout(timer);
  feedback.value = "";
  failed.value = false;
  copying.value = false;
}
watch(text, clearFeedback);
onBeforeUnmount(clearFeedback);

function rewind() {
  const area = output.value?.querySelector("textarea");
  if (!area) return;
  area.setSelectionRange(0, 0);
  area.scrollTop = 0;
}
// Replacing a textarea value can move its cursor to the end. Keep keyboard focus on the platform switch.
watch(text, rewind, { flush: "post" });
function focusPreview() {
  const panel = output.value;
  panel?.querySelector<HTMLElement>("textarea, .retry")?.focus({ preventScroll: !props.error });
  rewind();
}
defineExpose({ focusPreview });

async function copy() {
  if (!text.value || copying.value) return;
  clearFeedback();
  const current = revision;
  copying.value = true;
  await copyToClipboard(text.value, (result) => {
    if (revision !== current) return;
    copying.value = false;
    failed.value = result.color === "error";
    if (failed.value) {
      const area = output.value?.querySelector("textarea");
      area?.focus();
      area?.select();
      feedback.value = t("commands.manual");
    } else {
      feedback.value = t("commands.copied");
      timer = setTimeout(clearFeedback, 3000);
    }
  });
}

function download() {
  if (!text.value) return;
  const url = URL.createObjectURL(new Blob([text.value + "\n"], { type: "text/plain;charset=utf-8" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `penelope-${(props.backupId || "backup").replace(/[^a-z0-9_-]/gi, "-")}-recovery.txt`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 1000);
}
</script>

<template>
  <section class="command-output" :class="{ 'query-commands': !storage }" :aria-label="t('commands.preview')">
    <div class="command-heading">
      <h3>
        <Terminal :size="18" aria-hidden="true" />
        <template v-if="storage">{{ t("commands.transfer") }}</template>
        <template v-else
          ><span class="long-label">{{ t("commands.title") }}</span
          ><span class="short-label">{{ t("jobs.commands") }}</span></template
        >
        <span v-if="actions.length > 1" class="count">{{ actions.length }}</span>
      </h3>
      <fieldset v-if="!storage">
        <legend class="ui-sr-only">{{ t("commands.platform") }}</legend>
        <label v-for="item in platforms" :key="item.value">
          <input v-model="platform" class="ui-sr-only" type="radio" :name="platformGroup" :value="item.value" />
          {{ item.label }}
        </label>
      </fieldset>
    </div>
    <div ref="output" class="command-body" :aria-busy="loading || undefined">
      <div v-if="loading" role="status" class="state">
        <LoaderCircle :size="19" class="ui-spin" aria-hidden="true" /> {{ t("commands.generating") }}
      </div>
      <div v-else-if="error" class="state error" role="alert">
        <TriangleAlert :size="19" aria-hidden="true" />
        <span>{{ error }}</span>
        <UiButton class="retry" variant="outline" size="sm" @click="$emit('retry')">
          <RefreshCw aria-hidden="true" />{{ t("common.tryAgain") }}
        </UiButton>
      </div>
      <UiTextarea
        v-else
        :label="t('commands.title')"
        hide-label
        readonly
        spellcheck="false"
        :rows="storage ? 3 : 6"
        :model-value="text"
        :placeholder="storage ? t('commands.placeholder') : undefined"
      />
    </div>
    <div class="command-actions">
      <span role="status" :class="{ failed }">{{ feedback }}</span>
      <UiButton variant="outline" :disabled="!text" @click="download">
        <Download aria-hidden="true" />{{ t("commands.download") }}
      </UiButton>
      <UiButton :disabled="!text" :loading="copying" @click="copy">
        <Check v-if="feedback && !failed" aria-hidden="true" /><Copy v-else-if="!copying" aria-hidden="true" />
        {{ storage ? t("commands.copy") : t("commands.copyAll") }}
      </UiButton>
    </div>
  </section>
</template>

<style scoped>
.command-output {
  container: commands / inline-size;
  display: flex;
  flex-direction: column;
  min-width: 0;
  gap: 0.625rem;
}
.short-label {
  display: none;
}
.query-commands {
  flex: 1;
}
/* Let the command text scroll independently while its heading and actions remain in reach. */
.query-commands .command-body:has(textarea) {
  flex: 1;
  min-height: 6rem;
  contain: size;
}
.query-commands .command-body :deep(.ui-field) {
  display: block;
  height: 100%;
}
.command-heading,
.command-actions,
h3,
.state {
  display: flex;
  align-items: center;
  gap: var(--ui-space-2);
}
.command-heading,
.command-actions {
  flex-wrap: wrap;
  justify-content: space-between;
}
h3 svg {
  color: var(--ui-primary);
}
.count {
  padding: 0 0.4375rem;
  color: var(--ui-primary);
  background: var(--ui-subtle);
  border-radius: var(--ui-radius);
  font-size: var(--ui-text-sm);
  font-variant-numeric: tabular-nums;
}
fieldset {
  display: flex;
  min-width: 0;
  padding: 0.1875rem;
  border-radius: var(--ui-radius);
  background: var(--ui-subtle);
}
fieldset label {
  cursor: pointer;
  font-size: 0.8125rem;
  font-weight: 600;
  color: var(--ui-muted);
  padding: 0.375rem 0.75rem;
  border-radius: var(--ui-radius-sm);
}
fieldset label:has(:checked) {
  color: var(--ui-primary);
  background: var(--ui-surface);
  box-shadow: var(--ui-shadow);
}
fieldset label:has(:focus-visible) {
  outline: 3px solid var(--ui-focus);
  outline-offset: 1px;
}
.command-output :deep(textarea.ui-control) {
  display: block;
  width: 100%;
  field-sizing: content;
  resize: vertical;
  min-height: 5.25rem;
  max-height: clamp(9rem, 27dvh, 15rem);
  padding: 0.9375rem 1rem;
  background: color-mix(in srgb, var(--ui-deep-purple) 48%, #181723);
  color: var(--ui-sand);
  font: 0.8125rem / 1.65 var(--ui-mono);
  border: 1px solid transparent;
  white-space: pre-wrap;
  overflow-wrap: anywhere;
}
.query-commands .command-body :deep(textarea.ui-control) {
  field-sizing: fixed;
  resize: none;
  height: 100%;
  max-height: none;
}
.command-output :deep(textarea:placeholder-shown) {
  color: var(--ui-muted);
  border-color: var(--ui-border);
  background: var(--ui-subtle);
  font: inherit;
  resize: none;
}
.state {
  min-height: 5.25rem;
  padding: var(--ui-space-4);
  background: var(--ui-subtle);
  border-radius: var(--ui-radius);
  color: var(--ui-muted);
}
.state > svg {
  flex-shrink: 0;
}
.error {
  color: var(--ui-danger);
  background: var(--ui-danger-bg);
}
.state span {
  flex: 1;
  overflow-wrap: anywhere;
}
.command-actions {
  justify-content: flex-end;
}
.command-actions > span {
  margin-right: auto;
  color: var(--ui-success);
  font-weight: 600;
}
.command-actions .failed {
  color: var(--ui-danger);
}
@container commands (max-width: 28rem) {
  .command-actions > span:not(:empty) {
    width: 100%;
  }
  .command-actions .ui-button {
    padding-inline: 0.625rem;
    flex: 1;
  }
  .command-actions > span:empty {
    display: none;
  }
  .state {
    flex-wrap: wrap;
  }
  .state span {
    min-width: calc(100% - 2rem);
  }
  .command-output :deep(textarea.ui-control) {
    padding: 0.75rem;
  }
}
@container commands (max-width: 25rem) {
  .long-label {
    display: none;
  }
  .short-label {
    display: inline;
  }
  fieldset label {
    padding-inline: 0.5rem;
  }
  h3 {
    font-size: var(--ui-text-sm);
    gap: 0.375rem;
  }
}
@container commands (max-width: 21rem) {
  .query-commands h3 svg {
    display: none;
  }
  fieldset label {
    font-size: var(--ui-text-xs);
    padding-inline: 0.375rem;
  }
  .command-actions .ui-button {
    font-size: 0.8125rem;
    gap: 0.375rem;
  }
}
</style>
