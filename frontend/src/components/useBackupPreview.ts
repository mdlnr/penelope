import { useBackupRequest } from "@/components/useBackupRequest";
import { backupError } from "@/helpers/backups";
import type { Backup, CancelablePromise } from "@/models/api";

export function useBackupPreview<T>(
  source: () => Backup | undefined,
  load: (backup: Backup) => CancelablePromise<T>,
  message: string,
) {
  const {
    data: result,
    loading,
    error,
    retry,
  } = useBackupRequest(source, load, (reason) => [message, backupError(reason, "").trim()].filter(Boolean).join(" "));
  return { result, loading, error, retry };
}
