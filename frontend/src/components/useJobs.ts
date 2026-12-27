import { backupError } from "@/helpers/backups";
import { canRecover, jobKey, jobSearchText, localJobDate } from "@/helpers/jobs";
import { locale, t } from "@/i18n";
import { type Backup, DefaultService, type Job, JobStatus } from "@/models/api";
import type { PageRequest } from "@company/ui";
import { computed, onBeforeUnmount, ref, shallowRef, watch } from "vue";

// The API returns the overall and recoverable counts, but no count for arbitrary status filters.
// Keep normal pages server-side and search a bounded set of results, expanding it on demand.
const batchSize = 100;

export function useJobs(props: { backup: Backup; recoverable?: boolean }) {
  const search = ref("");
  const status = ref<string>();
  const recoveryDate = ref("");
  const latest = shallowRef<Job>();
  const terms = computed(() => search.value.trim().toLocaleLowerCase(locale.value).split(/\s+/).filter(Boolean));
  const filtering = computed(() => !!status.value || !!recoveryDate.value || !!terms.value.length);
  const filterKey = computed(() => JSON.stringify([props.backup.id, status.value, recoveryDate.value, terms.value]));
  const loaded = shallowRef<Job[]>([]);
  const indexed = computed(() => loaded.value.map((job) => jobSearchText(job, props.recoverable)));
  const dates = computed(() => loaded.value.map((job) => localJobDate(job.created)));
  const total = ref(0);
  const loading = ref(false);
  const failure = shallowRef<{ reason: unknown }>();
  const error = computed(() => (failure.value ? backupError(failure.value.reason, t("common.connection")) : ""));
  const more = ref(false);
  const rows = computed(() => {
    if (!filtering.value) return loaded.value;
    const statuses = status.value?.split(",");
    return loaded.value.filter(
      (job, i) =>
        (!statuses || (job.status && statuses.includes(job.status))) &&
        (!recoveryDate.value || dates.value[i] === recoveryDate.value) &&
        terms.value.every((term) => indexed.value[i].includes(term)),
    );
  });

  let first: Job[] | undefined;
  let active: ReturnType<typeof DefaultService.getSingleBackup> | undefined;
  let current: PageRequest = { page: 1, pageSize: 10 };
  let batch = 0;
  let retryBatch = 0;

  function cancel() {
    active?.cancel?.();
    active = undefined;
    loading.value = false;
  }
  onBeforeUnmount(cancel);

  function updateCount(backup: Backup, available: number) {
    const count = props.recoverable ? backup.recoverable_jobs_total : backup.jobs_total;
    if (count !== undefined) total.value = count;
    else if (!backup.jobs?.length) total.value = 0;
    else if (!total.value) total.value = available;
  }

  async function load(index = 0) {
    cancel();
    const id = props.backup.id;
    const filtered = filtering.value;
    const size = filtered ? batchSize : current.pageSize;
    const page = filtered ? index : current.page - 1;
    const statuses = props.recoverable ? JobStatus.FINISHED_OK : status.value;
    retryBatch = index;
    failure.value = undefined;
    if (!index) {
      batch = 0;
      loaded.value = [];
      more.value = false;
    }
    // A backup's embedded page mixes outcomes. Never use it to pick recovery points.
    if (
      !page &&
      !props.recoverable &&
      first &&
      first.length >= Math.min(total.value, size) &&
      (!statuses || first.length >= total.value)
    ) {
      loaded.value = first.slice(0, filtered && statuses ? first.length : size);
      more.value = filtered && loaded.value.length < total.value;
      return;
    }
    if (!id) return;
    loading.value = true;
    const request = DefaultService.getSingleBackup(id, size, page, statuses);
    active = request;
    try {
      const response = await request;
      if (active !== request) return;
      const jobs = response.jobs ?? [];
      if (!page && !statuses) first = jobs;
      const available = props.recoverable ? jobs.filter((job) => canRecover(job, id)) : jobs;
      updateCount(response, available.length);
      if (props.recoverable && !page) latest.value = available[0];
      if (!total.value) latest.value = undefined;
      if (index) {
        const existing = new Set(loaded.value.map(jobKey));
        loaded.value = [...loaded.value, ...available.filter((job) => !existing.has(jobKey(job)))];
      } else {
        loaded.value = available;
      }
      batch = index;
      more.value = filtered && jobs.length === batchSize && (index + 1) * batchSize < total.value;
    } catch (reason) {
      if (active === request) failure.value = { reason };
    } finally {
      if (active === request) {
        active = undefined;
        loading.value = false;
      }
    }
  }

  function changePage(request: PageRequest) {
    current = request;
    load();
  }

  watch(
    () => props.backup,
    (backup, previous) => {
      total.value = props.recoverable
        ? (backup.recoverable_jobs_total ?? 0)
        : (backup.jobs_total ?? backup.jobs?.length ?? 0);
      first = backup.jobs ?? (total.value === 0 ? [] : undefined);
      latest.value = undefined;
      if (previous) {
        current = { ...current, page: 1 };
        load();
      }
    },
    { immediate: true },
  );

  // Switching back to server pagination triggers the table's page-change event.
  watch([filtering, status], () => {
    if (filtering.value) load();
  });

  function refresh() {
    first = undefined;
    load();
  }

  function reset() {
    status.value = undefined;
    search.value = "";
    recoveryDate.value = "";
  }

  return {
    search,
    status,
    recoveryDate,
    latest,
    filtering,
    filterKey,
    rows,
    total,
    loading,
    error,
    more,
    checked: computed(() => loaded.value.length),
    changePage,
    reset,
    refresh,
    loadOlder: () => load(batch + 1),
    retry: () => load(retryBatch),
  };
}
