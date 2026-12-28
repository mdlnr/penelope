import { backupDraft, updatePayload } from "@/helpers/backupForm";
import { BackupStatus, BackupStrategy, DefaultService, type UpdateResponse } from "@/models/api";
import { expect, it, vi } from "vitest";

it("sends the canonical schedule field and returns a typed PATCH receipt", async () => {
  const draft = backupDraft({ strategy: BackupStrategy.SNAPSHOT, snapshot_options: { frequency_in_hours: 12 } });
  draft.snapshot_options.frequency_in_hours = 48;
  const receipt: UpdateResponse = {
    backup_id: "orders",
    status: BackupStatus.PREPARED,
    created: "2026-03-10T12:00:00Z",
    updated: "2026-03-11T12:00:00Z",
  };
  const fetch = vi.fn().mockResolvedValue(Response.json(receipt));
  vi.stubGlobal("fetch", fetch);
  try {
    const updated: UpdateResponse = await DefaultService.patchBackups(updatePayload("orders", draft));
    expect(updated).toEqual(receipt);
    expect(fetch).toHaveBeenCalledExactlyOnceWith("/api/backups", expect.objectContaining({ method: "PATCH" }));
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ backup_id: "orders", snapshot_frequency_in_hours: 48 });
  } finally {
    vi.unstubAllGlobals();
  }
});
