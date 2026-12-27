import { computed, ref, shallowRef, watch } from "vue";

// Lookups and previews follow the open dialog. Clear the previous result immediately,
// and never apply a response after the selection has changed or the dialog has closed.
export function useBackupRequest<K, T>(
  source: () => K | undefined,
  load: (key: K) => Promise<T> & { cancel?: () => void },
  message: (reason: unknown) => string,
) {
  const data = shallowRef<T>();
  const loading = ref(false);
  const failure = shallowRef<{ reason: unknown }>();
  const error = computed(() => (failure.value ? message(failure.value.reason) : ""));
  const revision = ref(0);
  watch(
    [source, revision],
    async ([key], _, onCleanup) => {
      data.value = undefined;
      failure.value = undefined;
      loading.value = key !== undefined;
      if (key === undefined) return;
      let active = true;
      try {
        const request = load(key);
        onCleanup(() => {
          active = false;
          request.cancel?.();
        });
        const response = await request;
        if (active) data.value = response;
      } catch (reason) {
        if (active) failure.value = { reason };
      } finally {
        if (active) loading.value = false;
      }
    },
    { immediate: true },
  );
  return { data, loading, error, retry: () => revision.value++ };
}
