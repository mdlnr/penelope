import { useBackupRequest } from "@/components/useBackupRequest";
import { backupError } from "@/helpers/backups";
import { DefaultService } from "@/models/api";

export function useBackup(id: () => string | undefined) {
  const {
    data: backup,
    loading,
    error: loadError,
    retry: reload,
  } = useBackupRequest(
    id,
    async (backupId) => ({ ...(await DefaultService.getSingleBackup(backupId)), id: backupId }),
    (reason) => backupError(reason, "Check your connection and try again."),
  );
  return { backup, loading, loadError, reload };
}
