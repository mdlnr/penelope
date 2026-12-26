// @vitest-environment jsdom
import BackupCreateDialog from "@/components/BackupCreateDialog.vue";
import { BackupStrategy, BackupType, DefaultService } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, nextTick } from "vue";

vi.mock("@/stores", () => ({
  useNotificationsStore: () => ({ addNotification: vi.fn(), handleError: vi.fn() }),
  usePrincipalStore: () => ({ principal: { getProjects: () => ["analytics"] } }),
}));
vi.mock("@/components/PricePrediction.vue", () => ({ default: { render: () => null } }));
vi.mock("@/components/ComplianceCheck.vue", () => ({ default: { render: () => null } }));

function field(label: string) {
  const item = Array.from(document.querySelectorAll("label")).find((el) => el.textContent?.trim().startsWith(label));
  return item?.control as HTMLInputElement | HTMLSelectElement;
}
async function setField(label: string, value: string) {
  const input = field(label);
  input.value = value;
  input.dispatchEvent(new Event(input instanceof HTMLSelectElement ? "change" : "input"));
  await nextTick();
}

it("validates the backup form and keeps evaluation separate from creation", async () => {
  vi.spyOn(DefaultService, "getConfigRegions").mockResolvedValue({ regions: ["eu"] });
  vi.spyOn(DefaultService, "getConfigStorageClasses").mockResolvedValue({ storage_classes: ["STANDARD"] });
  vi.spyOn(DefaultService, "getSourceProject").mockResolvedValue({ source_project: {} });
  vi.spyOn(DefaultService, "getBuckets").mockResolvedValue({ buckets: ["logs"] });
  const create = vi.spyOn(DefaultService, "postBackups").mockResolvedValue({});
  const created = vi.fn();
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(BackupCreateDialog, { modelValue: true, onCreated: created });
  try {
    app.mount(root);
    await vi.waitFor(() => expect(field("Project")).toBeTruthy());
    const submit = (value: string) => document.querySelector<HTMLButtonElement>(`button[value="${value}"]`)!.click();
    submit("create");
    expect(create).not.toHaveBeenCalled();
    await setField("Project", "analytics");
    await setField("Backup type", BackupType.CLOUD_STORAGE);
    await vi.waitFor(() => expect(field("Bucket name").disabled).toBe(false));
    await setField("Bucket name", "logs");
    field("Include paths").dispatchEvent(
      Object.assign(new Event("paste", { bubbles: true, cancelable: true }), {
        clipboardData: { getData: () => "events/\nreports/archive/\nevents/" },
      }),
    );
    await setField("RPO", "24");
    await setField("RTO", "60");
    await setField("Strategy", BackupStrategy.ONESHOT);
    await setField("Storage class", "STANDARD");
    await setField("Storage region", "eu");
    expect(document.querySelector("form")!.checkValidity()).toBe(true);
    submit("evaluate");
    await nextTick();
    expect(create).not.toHaveBeenCalled();
    submit("create");
    await vi.waitFor(() => expect(created).toHaveBeenCalledOnce());
    expect(create).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({
        project: "analytics",
        gcs_options: { bucket: "logs", include_prefixes: ["events/", "reports/archive/"] },
        strategy: BackupStrategy.SNAPSHOT,
        snapshot_options: { frequency_in_hours: 0 },
        recovery_time_objective: 60,
        recovery_point_objective: 24,
      }),
    );
  } finally {
    app.unmount();
    root.remove();
    vi.restoreAllMocks();
  }
});
