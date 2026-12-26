<script setup lang="ts">
import {
  type TableColumn,
  type ToastMessage,
  UiBadge,
  UiButton,
  UiCard,
  UiDataTable,
  UiDialog,
  UiInput,
  UiSelect,
  UiToasts,
} from "@company/ui";
import { Plus, Search } from "@lucide/vue";
import { ref } from "vue";

defineProps<{ loading?: boolean }>();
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
const messages = ref<ToastMessage[]>([]);
let nextId = 0;
function notify(message: string) {
  messages.value.push({ id: String(++nextId), message, tone: "success" });
}
const query = ref("");
const open = ref(false);
const name = ref("");
const region = ref("Europe");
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

  notify(title + " added to the demo.");
}
</script>

<template>
  <UiCard flush>
    <template #header>
      <UiInput v-model="query" type="search" label="Search projects" hide-label placeholder="Search projects">
        <template #prefix><Search /></template>
      </UiInput>
      <UiButton @click="open = true"><Plus aria-hidden="true" />New project</UiButton>
    </template>
    <UiDataTable
      :loading="loading"
      label="Projects"
      :rows="projects"
      :columns="columns"
      :query="query"
      :row-key="(row) => row.name"
    >
      <template #status="{ row }"
        ><UiBadge :tone="statuses[row.status]" dot>{{ row.status }}</UiBadge></template
      >
    </UiDataTable>
    <template #footer>Demo data resets on reload.</template>
  </UiCard>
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
</template>
<style scoped>
.stack {
  display: grid;
  gap: 20px;
}
</style>
