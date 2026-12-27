import { useBackupRequest } from "@/components/useBackupRequest";
import { type BackupDraft, usesNativeSnapshots } from "@/helpers/backupForm";
import { backupError } from "@/helpers/backups";
import { capitalize } from "@/helpers/filters";
import { t } from "@/i18n";
import { BackupType, DefaultService } from "@/models/api";
import { usePrincipalStore } from "@/stores";
import { type Ref, computed, reactive } from "vue";

export type BackupOptions = ReturnType<typeof useBackupOptions>;

export function useBackupOptions(open: Ref<boolean>, draft: Ref<BackupDraft>) {
  const principal = usePrincipalStore();
  const projects = computed(() => principal.principal.getProjects().sort());
  const storage = useBackupRequest(
    () => (open.value && projects.value.length > 0) || undefined,
    async () => {
      const [locations, classes] = await Promise.all([
        DefaultService.getConfigRegions(),
        DefaultService.getConfigStorageClasses(),
      ]);
      return {
        regions: locations.regions?.sort() ?? [],
        classes:
          classes.storage_classes?.sort().map((value) => ({ label: capitalize(value.toLowerCase()), value })) ?? [],
      };
    },
    (reason) => backupError(reason, t("form.storageError")),
  );
  const projectInfo = useBackupRequest(
    () => (open.value ? draft.value.project : undefined),
    async (project) => (await DefaultService.getSourceProject(project)).source_project,
    (reason) => backupError(reason, t("form.projectError")),
  );
  const sources = useBackupRequest(
    () => {
      const { project, type } = draft.value;
      return open.value && project && type ? { project, type } : undefined;
    },
    async ({ project, type }) => {
      const names =
        type === BackupType.CLOUD_STORAGE
          ? (await DefaultService.getBuckets(project)).buckets
          : (await DefaultService.getDatasets(project)).datasets;
      return names?.sort() ?? [];
    },
    (reason) => backupError(reason, t("form.sourceError")),
  );

  const missingStorage = computed(() => !storage.data.value?.classes.length || !storage.data.value?.regions.length);
  const unavailable = computed(
    () =>
      !!(draft.value.type && draft.value.project && !sources.data.value?.length) ||
      (!usesNativeSnapshots(draft.value) && missingStorage.value),
  );
  return reactive({ projects, storage, missingStorage, projectInfo, sources, unavailable });
}
