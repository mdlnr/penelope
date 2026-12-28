// @vitest-environment jsdom
import BackupEvaluation from "@/components/BackupEvaluation.vue";
import { type Backup, BackupStrategy, BackupType, CancelablePromise, DefaultService } from "@/models/api";
import { expect, it, vi } from "vitest";
import { createApp, h, nextTick, ref } from "vue";

vi.mock("vue-echarts", () => ({ default: { render: () => null } }));

it("displays the server's reason when a dual-region price is missing", async () => {
  const reason = "Cost estimates are unavailable for this dual-region combination.";
  vi.spyOn(DefaultService, "postBackupsCalculate").mockImplementation(
    () => new CancelablePromise((resolve) => resolve({ costs: [], unavailable_reason: reason })),
  );
  const backup: Backup = {
    type: BackupType.CLOUD_STORAGE,
    strategy: BackupStrategy.MIRROR,
    project: "source",
    target: { region: "europe-north1", dual_region: "europe-west4" },
  };
  vi.spyOn(DefaultService, "postBackupsCompliance").mockResolvedValue({ checks: [] });
  const root = document.createElement("div");
  const app = createApp({ render: () => h(BackupEvaluation, { backup }) });
  try {
    app.mount(root);
    await vi.waitFor(() => expect(root.textContent).toContain(reason));
    expect(root.textContent).not.toContain("€0.00");
  } finally {
    app.unmount();
    vi.restoreAllMocks();
  }
});

it("shows monthly GiB prices and clears the chart when switching to native snapshots", async () => {
  const backup = ref<Backup>({
    type: BackupType.BIG_QUERY,
    strategy: BackupStrategy.SNAPSHOT,
    project: "source",
    target: { region: "europe-west1", dual_region: "europe-west4" },
    snapshot_options: { lifetime_in_days: 30 },
  });
  const calculate = vi.spyOn(DefaultService, "postBackupsCalculate").mockImplementation(
    () =>
      new CancelablePromise((resolve) =>
        resolve({
          costs: Array.from({ length: 12 }, (_, i) => ({
            period: i + 1,
            currency: "EUR",
            cost: i === 0 ? 2.45 : 0,
            size_in_bytes: 2 ** 30,
          })),
        }),
      ),
  );
  vi.spyOn(DefaultService, "postBackupsCompliance").mockResolvedValue({ checks: [] });
  const root = document.createElement("div");
  const app = createApp({ render: () => h(BackupEvaluation, { backup: backup.value }) });
  try {
    app.mount(root);
    const toggle = () => root.querySelector<HTMLButtonElement>('[aria-label="Show monthly table"]');
    await vi.waitFor(() => expect(toggle()).toBeTruthy());
    toggle()!.click();
    await nextTick();
    expect(root.querySelectorAll("tr")).toHaveLength(12);
    expect(calculate).toHaveBeenCalledExactlyOnceWith(
      expect.objectContaining({ target: { region: "europe-west1", dual_region: "europe-west4" } }),
    );
    expect(root.querySelector("tr")?.textContent).toBe("Month 1€2.45");
    expect(root.querySelectorAll("tr")[11].textContent).toBe("Month 12€0.00");
    expect(root.textContent).toContain("1 GiB");
    expect(root.textContent).toContain("30 days");
    backup.value = {
      type: BackupType.BIG_QUERY,
      strategy: BackupStrategy.SNAPSHOT,
      bigquery_options: { use_native_table_snapshots: true },
    };
    await nextTick();
    expect(root.textContent).toContain("does not cover native BigQuery snapshots");
    expect(root.querySelectorAll("tr")).toHaveLength(0);
    expect(calculate).toHaveBeenCalledOnce();
  } finally {
    app.unmount();
    vi.restoreAllMocks();
  }
});
