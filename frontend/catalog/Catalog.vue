<script setup lang="ts">
import {
  type TableColumn,
  type ToastMessage,
  type Tone,
  UiBadge,
  UiButton,
  UiCard,
  UiCheckbox,
  UiDataTable,
  UiDialog,
  UiInput,
  UiSelect,
  UiTabs,
  UiTagsInput,
  UiToasts,
} from "@company/ui";
import { Boxes, Copy, Moon, Plus, Search, Sun } from "@lucide/vue";
import { ref, watchEffect } from "vue";

import { version } from "../packages/ui/package.json";
import Brand from "./Brand.vue";

const dark = ref(false);
watchEffect(() => {
  document.documentElement.dataset.theme = dark.value ? "dark" : "light";
});
const tab = ref("components");
const tabs = [
  { label: "Components", value: "components" },
  { label: "Patterns", value: "patterns" },
  { label: "Brand", value: "brand" },
  { label: "Tokens", value: "tokens" },
];
const statuses = {
  Active: "success",
  Pending: "warning",
  Failed: "danger",
  Draft: "neutral",
  Running: "info",
} as const;
interface Project {
  name: string;
  region: string;
  status: keyof typeof statuses;
}
const projects = ref<Project[]>([
  { name: "Analytics", region: "Europe", status: "Active" },
  { name: "Inventory", region: "Asia", status: "Running" },
  { name: "Reporting", region: "Europe", status: "Pending" },
  { name: "Forecast", region: "Americas", status: "Draft" },
]);
const columns: TableColumn<Project>[] = [
  { key: "name", label: "Project" },
  { key: "region", label: "Region" },
  { key: "status", label: "Status" },
];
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
const query = ref("");
const open = ref(false);
const name = ref("");
const region = ref("Europe");
const tags = ref(["Engineering", "Data"]);
const alerts = ref(true);
const error = ref("");
function create() {
  const title = name.value.trim();
  if (!title || projects.value.some((p) => p.name.toLowerCase() === title.toLowerCase())) {
    error.value = "Enter a unique project name.";
    return;
  }
  projects.value.unshift({ name: title, region: region.value, status: "Draft" });
  open.value = false;
  name.value = query.value = error.value = "";
  tab.value = "patterns";
  notify(title + " added to the demo.");
}
</script>

<template>
  <header>
    <div class="wrap row">
      <Boxes aria-hidden="true" class="mark" :size="28" />
      <strong>Company UI</strong><UiBadge>v{{ version }}</UiBadge>
      <UiButton class="push" variant="outline" size="sm" @click="dark = !dark">
        <Sun v-if="dark" aria-hidden="true" /><Moon v-else aria-hidden="true" /> {{ dark ? "Light" : "Dark" }} mode
      </UiButton>
    </div>
  </header>
  <main class="wrap">
    <h1>Component library</h1>
    <p>Explore the shared Vue components, try a workflow or copy a design token.</p>
    <UiTabs v-model="tab" label="Library sections" :items="tabs">
      <template #components>
        <div class="grid">
          <UiCard>
            <template #header
              ><h2>Buttons</h2>
              <code>UiButton</code></template
            >
            <div class="row">
              <UiButton @click="open = true"><Plus aria-hidden="true" />New project</UiButton>
              <UiButton variant="outline" @click="notify('Changes saved')">Save</UiButton>
              <UiButton variant="ghost" @click="tab = 'patterns'">View projects</UiButton>
            </div>
            <div class="row">
              <UiButton variant="danger" @click="notify('Example error notification', 'danger')">Show error</UiButton>
              <UiButton loading>Saving</UiButton><UiButton disabled>Disabled</UiButton>
            </div>
          </UiCard>
          <UiCard>
            <template #header
              ><h2>Status badges</h2>
              <code>UiBadge</code></template
            >
            <div v-for="dot in [true, false]" :key="String(dot)" class="row">
              <UiBadge v-for="(tone, label) in statuses" :key="label" :tone="tone" :dot="dot">{{ label }}</UiBadge>
            </div>
          </UiCard>
          <UiCard>
            <template #header
              ><h2>Text fields</h2>
              <code>UiInput</code></template
            >
            <div class="stack">
              <UiInput
                label="Display name"
                placeholder="Alex Morgan"
                hint="Visible to your team"
                help="Use the name your teammates will recognize in the project list."
              />
              <UiInput
                label="Work email"
                type="email"
                model-value="alex@"
                readonly
                error="Enter a complete email address."
              />
            </div>
          </UiCard>
          <UiCard>
            <template #header
              ><h2>Selection</h2>
              <code>UiTagsInput · UiCheckbox</code></template
            >
            <div class="stack">
              <UiTagsInput v-model="tags" label="Teams" hint="Press Enter to add a team." />
              <UiCheckbox v-model="alerts" label="Send weekly updates" />
            </div>
          </UiCard>
        </div>
      </template>
      <template #patterns>
        <UiCard flush>
          <template #header>
            <UiInput v-model="query" type="search" label="Search projects" hide-label placeholder="Search projects">
              <template #prefix><Search /></template>
            </UiInput>
            <UiButton @click="open = true"><Plus aria-hidden="true" />New project</UiButton>
          </template>
          <UiDataTable label="Projects" :rows="projects" :columns="columns" :query="query" :row-key="(row) => row.name">
            <template #status="{ row }"
              ><UiBadge :tone="statuses[row.status]" dot>{{ row.status }}</UiBadge></template
            >
          </UiDataTable>
          <template #footer>Demo data resets on reload.</template>
        </UiCard>
      </template>
      <template #brand><Brand @copy="copy" /></template>
      <template #tokens>
        <div class="grid">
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
      </template>
    </UiTabs>
    <UiDialog v-model="open" title="New project" description="This example only changes the local demo.">
      <form id="create" class="stack" @submit.prevent="create">
        <UiInput v-model="name" label="Project name" required :error="error" @input="error = ''" />
        <UiSelect v-model="region" label="Region" required :options="['Europe', 'Asia', 'Americas']" />
      </form>
      <template #footer>
        <UiButton variant="outline" @click="open = false">Cancel</UiButton>
        <UiButton type="submit" form="create">Create project</UiButton>
      </template>
    </UiDialog>
    <UiToasts :messages="messages" @dismiss="messages = messages.filter((item) => item.id !== $event)" />
  </main>
</template>

<style>
body {
  margin: 0;
  background: var(--ui-canvas);
  color: var(--ui-ink);
  font: var(--ui-text-sm) / 1.5 var(--ui-font);
}
</style>
<style scoped>
.wrap {
  width: min(1120px, 92%);
  margin: auto;
}
header {
  background: var(--ui-surface);
  border-bottom: 1px solid var(--ui-border);
  padding: 16px 0;
}
strong {
  font-size: 17px;
}
.mark {
  color: var(--ui-primary);
}
.push {
  margin-left: auto;
}
h1,
h2,
strong {
  font-family: var(--ui-font-heading);
  font-weight: 600;
}
h1 {
  margin: 42px 0 4px;
  font-size: clamp(26px, 4vw, 36px);
  letter-spacing: -0.035em;
}
p {
  margin: 0 0 26px;
  font-size: var(--ui-text-md);
  color: var(--ui-muted);
}
h2 {
  font-size: var(--ui-text-md);
  margin: 0;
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
.row + .row:not(.swatch) {
  margin-top: 20px;
}
.grid,
.stack {
  display: grid;
  gap: 20px;
}
.grid {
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
