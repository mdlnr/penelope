// @vitest-environment jsdom
import BackupDetails from "@/components/BackupDetails.vue";
import BackupViewDialog from "@/components/BackupViewDialog.vue";
import {
  ApiError,
  type Backup,
  BackupStatus,
  BackupStrategy,
  BackupType,
  DefaultService,
  Role,
  TrashcanCleanupStatus,
} from "@/models/api";
import { usePrincipalStore } from "@/stores";
import { createPinia } from "pinia";
import { expect, it, vi } from "vitest";
import { createApp, h, nextTick, ref } from "vue";

vi.mock("@/components/PricePrediction.vue", () => ({ default: { render: () => null } }));
vi.mock("@/components/ComplianceCheck.vue", () => ({ default: { render: () => null } }));

const mirror: Backup = {
  id: "mirror",
  project: "source",
  sink: "destination",
  sink_project: "recovery",
  type: BackupType.CLOUD_STORAGE,
  strategy: BackupStrategy.MIRROR,
  status: BackupStatus.RUNNING,
  trashcan_cleanup_status: TrashcanCleanupStatus.NOOP,
  target: { region: "europe-west4", dual_region: "europe-west1" },
};
const button = (text: string) =>
  Array.from(document.querySelectorAll("button")).find((el) => el.textContent?.trim() === text);

async function signedIn(role: Role) {
  const pinia = createPinia();
  vi.spyOn(DefaultService, "getUsersMe").mockResolvedValue({
    User: { Email: "user@example.com" },
    RoleBindings: [{ Project: "source", Role: role }],
  });
  await usePrincipalStore(pinia).principal.initPrincipal();
  return pinia;
}

it("only shows manual cleanup for an owner with a usable mirror and idle or failed cleanup", async () => {
  const backup = ref<Backup>({ ...mirror });
  const pinia = await signedIn(Role.OWNER);
  const app = createApp({ render: () => h(BackupDetails, { backup: backup.value }) });
  const root = document.createElement("div");
  document.body.append(root);
  try {
    app.use(pinia).mount(root);
    expect(root.textContent).toContain("europe-west1");
    expect(button("Clean up trashcan")).toBeTruthy();
    for (const [status, label] of [
      [TrashcanCleanupStatus.SCHEDULED, "Scheduled"],
      [TrashcanCleanupStatus.IN_PROGRESS, "Cleanup in progress"],
    ] as const) {
      backup.value = { ...mirror, trashcan_cleanup_status: status };
      await nextTick();
      expect(root.textContent).toContain(label);
      expect(button("Clean up trashcan")).toBeUndefined();
    }
    backup.value = { ...mirror, trashcan_cleanup_status: TrashcanCleanupStatus.ERROR };
    await nextTick();
    expect(button("Clean up trashcan")).toBeTruthy();
    for (const patch of [
      { type: BackupType.BIG_QUERY },
      { strategy: BackupStrategy.SNAPSHOT },
      {
        type: BackupType.BIG_QUERY,
        strategy: BackupStrategy.SNAPSHOT,
        bigquery_options: { use_native_table_snapshots: true },
      },
      { sink: "" },
      { status: BackupStatus.PROVISIONING },
      { status: BackupStatus.TO_DELETE },
      { status: BackupStatus.BACKUP_DELETED },
      { deleted: "2026-01-01" },
    ]) {
      backup.value = { ...mirror, ...patch };
      await nextTick();
      expect(root.textContent).not.toContain("Trashcan cleanup");
      expect(button("Clean up trashcan")).toBeUndefined();
    }
    backup.value = { ...mirror, project: "other" };
    await nextTick();
    expect(button("Clean up trashcan")).toBeUndefined();
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});

it("shows cleanup state to viewers without offering deletion", async () => {
  const pinia = await signedIn(Role.VIEWER);
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(BackupDetails, { backup: mirror });
  try {
    app.use(pinia).mount(root);
    expect(root.textContent).toContain("No cleanup scheduled");
    expect(button("Clean up trashcan")).toBeUndefined();
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});

it.each([204, 409])("confirms once and refreshes the mirror after HTTP %i", async (status) => {
  const pinia = await signedIn(Role.OWNER);
  const get = vi
    .spyOn(DefaultService, "getSingleBackup")
    .mockResolvedValueOnce(mirror)
    .mockResolvedValue({ ...mirror, trashcan_cleanup_status: TrashcanCleanupStatus.IN_PROGRESS });
  const cleanup = vi.spyOn(DefaultService, "postTrashcansCleanUp").mockResolvedValue(undefined);
  if (status === 409) {
    const url = "/api/trashcans/mirror/clean_up";
    cleanup.mockRejectedValueOnce(
      new ApiError(
        { method: "POST", url },
        { url, status, statusText: "Conflict", ok: false, body: {} },
        "Already scheduled",
      ),
    );
  }
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(BackupViewDialog, { id: mirror.id });
  try {
    app.use(pinia).mount(root);
    await vi.waitFor(() => expect(button("Clean up trashcan")).toBeTruthy());
    button("Clean up trashcan")!.click();
    await vi.waitFor(() => expect(button("Clean up")).toBeTruthy());
    expect(cleanup).not.toHaveBeenCalled();
    const confirm = button("Clean up")!;
    confirm.click();
    confirm.click();
    await vi.waitFor(() => expect(document.body.textContent).toContain("Cleanup in progress"));
    expect(cleanup).toHaveBeenCalledExactlyOnceWith("mirror");
    expect(document.body.textContent?.includes("Trashcan cleanup requested")).toBe(status === 204);
    expect(get).toHaveBeenCalledTimes(2);
    expect(button("Clean up trashcan")).toBeUndefined();
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
