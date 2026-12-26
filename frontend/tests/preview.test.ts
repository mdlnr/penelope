import { useBackupPreview } from "@/components/useBackupPreview";
import { type Backup, CancelablePromise } from "@/models/api";
import { expect, it, vi } from "vitest";
import { effectScope, nextTick, ref } from "vue";

const addNotification = vi.hoisted(() => vi.fn());
vi.mock("@/stores", () => ({ useNotificationsStore: () => ({ addNotification }) }));

it("cancels outdated previews and ignores the previous result and cancellation", async () => {
  const form = ref<Backup | undefined>({ project: "first" });
  const first = new CancelablePromise<string>(() => {});
  const second = new CancelablePromise<string>((resolve) => resolve("current"));
  const scope = effectScope();
  const preview = scope.run(() =>
    useBackupPreview(
      () => form.value,
      (backup) => (backup.project === "first" ? first : second),
      "Preview failed",
    ),
  )!;
  expect(preview.loading.value).toBe(true);
  form.value = { project: "second" };
  await nextTick();
  expect(first.isCancelled).toBe(true);
  await vi.waitFor(() => expect(preview.result.value).toBe("current"));
  expect(preview.loading.value).toBe(false);
  form.value = undefined;
  await nextTick();
  expect(preview.result.value).toBeUndefined();
  expect(addNotification).not.toHaveBeenCalled();
  scope.stop();
});
