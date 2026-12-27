// @vitest-environment jsdom
import BackupRecovery from "@/components/BackupRecovery.vue";
import RecoveryCommands from "@/components/RecoveryCommands.vue";
import { bucketError, transferPreview } from "@/helpers/recovery";
import { BackupType } from "@/models/api";
import { afterEach, expect, it, vi } from "vitest";
import { type App, createApp, nextTick } from "vue";

let app: App | undefined;
const root = document.createElement("div");
function start(userAgent = "Darwin") {
  const writeText = vi.fn().mockResolvedValue(undefined);
  vi.stubGlobal("navigator", { userAgent, clipboard: { writeText } });
  document.body.append(root);
  app = createApp(RecoveryCommands, { actions: ['one "first"', 'two "second"'], backupId: "test/backup" });
  app.mount(root);
  return { writeText, area: root.querySelector("textarea")! };
}
const button = (text: string) =>
  Array.from(root.querySelectorAll("button")).find((item) => item.textContent?.trim() === text)!;
afterEach(() => {
  app?.unmount();
  app = undefined;
  root.remove();
  vi.useRealTimers();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

it("copies the displayed platform's commands and selects them for manual copy when permission is denied", async () => {
  const { writeText, area } = start();
  expect(area.value).toBe("one 'first'\n\ntwo 'second'");
  button("Copy commands").click();
  await vi.waitFor(() => expect(root.textContent).toContain("Copied to clipboard"));
  expect(writeText).toHaveBeenCalledExactlyOnceWith(area.value);
  area.scrollTop = 500;
  root.querySelector<HTMLInputElement>('input[value="windows"]')!.click();
  await nextTick();
  expect(root.textContent).not.toContain("Copied to clipboard");
  expect(area.value).toBe('one "first"\n\ntwo "second"');
  expect([area.selectionStart, area.scrollTop]).toEqual([0, 0]);
  writeText.mockRejectedValueOnce(new Error("Blocked"));
  button("Copy commands").click();
  await vi.waitFor(() => expect(root.textContent).toContain("Copy the selected text manually"));
  expect(writeText).toHaveBeenLastCalledWith(area.value);
  expect(document.activeElement).toBe(area);
  expect([area.selectionStart, area.selectionEnd]).toEqual([0, area.value.length]);
});

it("ignores stale clipboard feedback when the command changes", async () => {
  const { writeText, area } = start("Mozilla/5.0 (Windows NT 10.0; Win64)");
  expect(area.value).toBe('one "first"\n\ntwo "second"');
  const pending = Promise.withResolvers<void>();
  writeText.mockReturnValueOnce(pending.promise);
  button("Copy commands").click();
  await nextTick();
  expect(button("Copy commands").disabled).toBe(true);
  root.querySelector<HTMLInputElement>('input[value="unix"]')!.click();
  await nextTick();
  pending.resolve();
  await pending.promise;
  await nextTick();
  expect(root.textContent).not.toContain("Copied to clipboard");
  expect(button("Copy commands").disabled).toBe(false);
});

it("downloads the visible preview as plain text with a safe filename and releases its URL", async () => {
  const { area } = start();
  vi.useFakeTimers();
  const createObjectURL = vi.fn<(blob: Blob) => string>().mockReturnValue("blob:recovery");
  const revokeObjectURL = vi.fn();
  vi.stubGlobal("URL", { createObjectURL, revokeObjectURL });
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => {});
  button("Download .txt").click();
  expect(click).toHaveBeenCalledOnce();
  expect(click.mock.contexts[0]).toMatchObject({
    href: "blob:recovery",
    download: "penelope-test-backup-recovery.txt",
  });
  vi.advanceTimersByTime(1001);
  expect(revokeObjectURL).toHaveBeenCalledExactlyOnceWith("blob:recovery");
  vi.useRealTimers();
  const blob = createObjectURL.mock.calls[0][0];
  expect(blob.type).toBe("text/plain;charset=utf-8");
  const reader = new FileReader();
  const read = new Promise((resolve) => (reader.onload = () => resolve(reader.result)));
  reader.readAsText(blob);
  expect(await read).toBe(area.value + "\n");
});

it("accepts bucket names or root URIs and rejects paths, invalid names and self-transfers", () => {
  expect(transferPreview(" gs://source/ ", "gs://dotted.test_1/")).toEqual({
    error: "",
    command: "gcloud transfer jobs create gs://source gs://dotted.test_1",
  });
  const segment = "a".repeat(63);
  const longest = [segment, segment, segment, "b".repeat(30)].join(".");
  expect(bucketError(longest)).toBe("");
  for (const name of [
    "",
    "ab",
    "source",
    "gs://source/",
    "gs://other/folder",
    "has spaces",
    "x;run",
    "UPPER",
    "-odd",
    "end-",
    "a..b",
    "192.168.9.9",
    "goog-demo",
    "demo-google",
    segment + "b",
    longest + "x",
  ]) {
    const preview = transferPreview("source", name);
    expect(preview.command, name).toBe("");
    expect(preview.error, name).toBeTruthy();
  }
  expect(transferPreview("bad\nsource", "destination").command).toBe("");
});

it("does not offer a transfer when the backup bucket is missing or malformed", () => {
  app = createApp(BackupRecovery, { backup: { type: BackupType.CLOUD_STORAGE, sink: "bad bucket" } });
  app.mount(root);
  expect(root.textContent).toContain("A valid backup bucket");
  expect(root.querySelector("textarea")).toBeNull();
  expect(button("Copy command")).toBeUndefined();
});
