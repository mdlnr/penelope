import type { Backup, CancelablePromise } from "@/models/api";
import Notification from "@/models/notification";
import { useNotificationsStore } from "@/stores";
import { ref, shallowRef, watch } from "vue";

// Cost and compliance previews follow the current form, including rapid changes.
export function useBackupPreview<T>(
  source: () => Backup | undefined,
  load: (backup: Backup) => CancelablePromise<T>,
  message: string,
) {
  const store = useNotificationsStore();
  const result = shallowRef<T>();
  const loading = ref(false);
  watch(
    source,
    async (backup, _, onCleanup) => {
      result.value = undefined;
      loading.value = !!backup;
      if (!backup) return;
      const request = load(backup);
      let current = true;
      onCleanup(() => {
        current = false;
        request.cancel();
      });
      try {
        const response = await request;
        if (current) result.value = response;
      } catch {
        if (current) store.addNotification(new Notification({ message, color: "warning" }));
      } finally {
        if (current) loading.value = false;
      }
    },
    { immediate: true },
  );
  return { result, loading };
}
