<script setup lang="ts">
import BackupFields from "@/components/BackupFields.vue";
import ComplianceCheck from "@/components/ComplianceCheck.vue";
import PricePrediction from "@/components/PricePrediction.vue";
import { backupDraft, createPayload } from "@/helpers/backupForm";
import { capitalize } from "@/helpers/filters";
import { BackupType, type CreateRequest, DefaultService, type SourceProject } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore, usePrincipalStore } from "@/stores";
import { type Choice, UiButton, UiDialog, UiEmptyState, UiInput, UiSelect } from "@company/ui";
import { computed, ref, useId, watch } from "vue";

const open = defineModel<boolean>({ required: true });
const emit = defineEmits<{ created: [] }>();
const principal = usePrincipalStore();
const notifications = useNotificationsStore();
const formId = useId();
const draft = ref(backupDraft());
const preview = ref<CreateRequest>();
const projects = computed(() => principal.principal.getProjects().sort());
const projectInfo = ref<SourceProject>();
const regions = ref<string[]>([]);
const storageClasses = ref<Choice[]>([]);
const sourceNames = ref<string[]>([]);
const loading = ref(false);
const loadingNames = ref(false);
const saving = ref(false);
const failed = ref(false);
const backupTypes: Choice[] = [
  { label: "Cloud Storage", value: BackupType.CLOUD_STORAGE },
  { label: "BigQuery", value: BackupType.BIG_QUERY },
];

watch(
  open,
  (visible, _, onCleanup) => {
    if (!visible) return;
    let current = true;
    onCleanup(() => (current = false));
    draft.value = backupDraft();
    loading.value = true;
    failed.value = false;
    Promise.all([DefaultService.getConfigRegions(), DefaultService.getConfigStorageClasses()])
      .then(([locations, classes]) => {
        if (!current) return;
        regions.value = locations.regions?.sort() ?? [];
        storageClasses.value =
          classes.storage_classes?.sort().map((value) => ({ label: capitalize(value.toLowerCase()), value })) ?? [];
      })
      .catch((error) => {
        if (!current) return;
        failed.value = true;
        notifications.handleError(error);
      })
      .finally(() => {
        if (current) loading.value = false;
      });
  },
  { immediate: true },
);

watch(
  () => draft.value.project,
  (project, _, onCleanup) => {
    projectInfo.value = undefined;
    if (!project) return;
    let current = true;
    onCleanup(() => (current = false));
    DefaultService.getSourceProject(project)
      .then(({ source_project }) => {
        if (current) projectInfo.value = source_project;
      })
      .catch((error) => {
        if (current) notifications.handleError(error);
      });
  },
);

watch([() => draft.value.project, () => draft.value.type], ([project, type], _, onCleanup) => {
  sourceNames.value = [];
  draft.value.gcs_options.bucket = undefined;
  draft.value.bigquery_options.dataset = undefined;
  loadingNames.value = false;
  if (!project || !type) return;
  let current = true;
  onCleanup(() => (current = false));
  loadingNames.value = true;
  const names =
    type === BackupType.CLOUD_STORAGE
      ? DefaultService.getBuckets(project).then((response) => response.buckets)
      : DefaultService.getDatasets(project).then((response) => response.datasets);
  names
    .then((items) => {
      if (current) sourceNames.value = items ?? [];
    })
    .catch((error) => {
      if (current) notifications.handleError(error);
    })
    .finally(() => {
      if (current) loadingNames.value = false;
    });
});

watch(draft, () => (preview.value = undefined), { deep: true });

function submit(event: SubmitEvent) {
  if (loading.value || loadingNames.value || saving.value || failed.value) return;
  const payload = createPayload(draft.value);
  if (event.submitter?.getAttribute("value") === "evaluate") {
    preview.value = payload;
    return;
  }
  saving.value = true;
  DefaultService.postBackups(payload)
    .then(() => {
      notifications.addNotification(new Notification({ message: "Backup created", color: "success" }));
      open.value = false;
      emit("created");
    })
    .catch(notifications.handleError)
    .finally(() => (saving.value = false));
}
</script>

<template>
  <UiDialog v-model="open" title="Create backup" size="lg" :loading="loading || saving" :persistent="saving">
    <UiEmptyState v-if="failed" title="Unable to load backup settings" description="Close this window and try again." />
    <form v-else-if="!loading" :id="formId" @submit.prevent="submit">
      <fieldset :disabled="saving" class="min-w-0">
        <BackupFields v-model="draft" :regions="regions" :storage-classes="storageClasses">
          <template #source>
            <UiSelect label="Project" required :options="projects" v-model="draft.project" />
            <template v-if="projectInfo">
              <UiInput label="Data owner" readonly :model-value="projectInfo.data_owner" />
              <UiInput label="Availability class" readonly :model-value="projectInfo.availability_class" />
            </template>
            <UiSelect label="Backup type" required :options="backupTypes" v-model="draft.type" />
            <UiSelect
              v-if="draft.type === BackupType.CLOUD_STORAGE"
              label="Bucket name"
              required
              :options="sourceNames"
              :loading="loadingNames"
              v-model="draft.gcs_options.bucket"
            />
            <UiSelect
              v-else-if="draft.type === BackupType.BIG_QUERY"
              label="Dataset"
              required
              :options="sourceNames"
              :loading="loadingNames"
              v-model="draft.bigquery_options.dataset"
            />
          </template>
        </BackupFields>
      </fieldset>
    </form>
    <div v-if="preview" class="grid md:grid-cols-2 gap-6 mt-6 border-t border-border pt-5">
      <PricePrediction :backup="preview" />
      <ComplianceCheck :backup="preview" />
    </div>
    <template #footer>
      <UiButton variant="ghost" :disabled="saving" @click="open = false">Cancel</UiButton>
      <UiButton
        :form="formId"
        type="submit"
        value="evaluate"
        variant="outline"
        :disabled="loading || loadingNames || saving || failed"
        >Evaluate</UiButton
      >
      <UiButton
        :form="formId"
        type="submit"
        value="create"
        :disabled="loading || loadingNames || failed"
        :loading="saving"
        >Create</UiButton
      >
    </template>
  </UiDialog>
</template>
