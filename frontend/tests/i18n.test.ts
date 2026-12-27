// @vitest-environment jsdom
import App from "@/App.vue";
import { backupDraft, createPayload, updatePayload } from "@/helpers/backupForm";
import { backupSearchText } from "@/helpers/backupList";
import { backupSchedule, formatBackupTime, formatDays } from "@/helpers/backups";
import { complianceSummary, estimateUnavailable, formatCost, storageEstimate } from "@/helpers/evaluation";
import { jobSearchText } from "@/helpers/jobs";
import { bucketError, transferPreview } from "@/helpers/recovery";
import { type MessageKey, locale, t, useLanguagePreference } from "@/i18n";
import de from "@/i18n/de.json";
import en from "@/i18n/en.json";
import { BackupStatus, BackupStrategy, DefaultService, JobStatus } from "@/models/api";
import { afterEach, expect, it, vi } from "vitest";
import { createApp, effectScope, nextTick } from "vue";

afterEach(() => {
  vi.restoreAllMocks();
  vi.unstubAllEnvs();
  vi.unstubAllGlobals();
  localStorage.clear();
  locale.value = "en";
  document.documentElement.lang = "en";
});

it("keeps English and German message keys and interpolation parameters aligned", () => {
  function placeholders(catalog: typeof en) {
    return Object.fromEntries(
      Object.entries(catalog).flatMap(([group, entries]) =>
        Object.entries(entries).map(([name, text]) => {
          const key = `${group}.${name}` as MessageKey;
          const names = [...new Set(text.match(/\{\w+\}/g) ?? [])].sort();
          const params = Object.fromEntries(names.map((token) => [token.slice(1, -1), 2]));
          const rendered = t(key, params);
          expect(rendered, key).not.toBe(key);
          expect(rendered.trim(), key).not.toBe("");
          return [key, names];
        }),
      ),
    );
  }
  const english = placeholders(en);
  locale.value = "de";
  expect(placeholders(de)).toEqual(english);
});

it("localizes display, pluralization and search without changing request fields or check ordering", () => {
  const draft = backupDraft({
    status: BackupStatus.PAUSED,
    strategy: BackupStrategy.SNAPSHOT,
    snapshot_options: { lifetime_in_days: 30, frequency_in_hours: 0 },
  });
  const create = createPayload(draft);
  const update = updatePayload("demo-1", draft);
  const checks = [{ passed: true }, { field: "target.region" }, { passed: false, description: "Server text" }];
  const english = complianceSummary(checks);
  locale.value = "de";
  expect(backupSchedule(draft)).toBe("Einmalig");
  expect(backupSearchText(draft)).toContain("pausiert");
  expect(backupSearchText(draft)).toContain("einmaliger snapshot");
  expect(jobSearchText({ status: JobStatus.FINISHED_OK })).toContain("erfolgreich");
  expect(formatDays(1)).toBe("1 Tag");
  expect(formatDays(30)).toBe("30 Tage");
  expect(t("selection.delete", 1)).toBe("1 Backup löschen?");
  expect(t("selection.delete", 2)).toBe("2 Backups löschen?");
  expect(formatCost(1234.56, "EUR")).toMatch(/^1\.234,56\s€$/);
  expect(storageEstimate(draft, [{ size_in_bytes: 1.5 * 2 ** 30 }]).size).toBe("1,5 GiB");
  const instant = "2026-03-29T01:30:00Z";
  expect(formatBackupTime(instant)).toBe(
    new Intl.DateTimeFormat("de", { dateStyle: "medium", timeStyle: "medium" }).format(new Date(instant)),
  );
  const german = complianceSummary(checks);
  expect(german.rows.map((row) => row.status)).toEqual(english.rows.map((row) => row.status));
  expect(german.rows[0]).toMatchObject({ title: "Server text", status: "failed" });
  expect(german.rows[1]).toMatchObject({ title: "Prüfung 2", field: "die Speicherregion" });
  expect(createPayload(draft)).toEqual(create);
  expect(updatePayload("demo-1", draft)).toEqual(update);
});

it("keeps request eligibility and transfer previews independent of translations", () => {
  vi.stubEnv("MODE", "mock");
  for (const language of ["en", "de"] as const) {
    locale.value = language;
    expect(estimateUnavailable({ status: BackupStatus.FINISHED })).toBe("finished");
    expect(bucketError("folder/file")).toBe("path");
    expect(transferPreview("archive", "archive")).toEqual({ error: "source", command: "" });
    expect(transferPreview("archive", "folder/file")).toEqual({ error: "path", command: "" });
    expect(transferPreview("archive", "destination").command).toBe(
      "# gcloud transfer jobs create gs://archive gs://destination",
    );
  }
});

it("can switch languages with unavailable browser storage", async () => {
  vi.stubGlobal("localStorage", {
    getItem: () => {
      throw new Error("storage disabled");
    },
    setItem: () => {
      throw new Error("storage disabled");
    },
  });
  const scope = effectScope();
  try {
    scope.run(useLanguagePreference);
    locale.value = "de";
    await nextTick();
    expect(t("backup.create")).toBe("Backup erstellen");
  } finally {
    scope.stop();
  }
});

it("uses the saved language and switches app and shared controls without refetching or clearing selection", async () => {
  localStorage.setItem("penelope.locale", "de");
  vi.stubEnv("MODE", "mock");
  vi.stubGlobal("fetch", vi.fn());
  const { registerPlugins } = await import("@/plugins");
  const root = document.createElement("div");
  document.body.append(root);
  const app = createApp(App);
  const load = vi.spyOn(DefaultService, "getBackups");
  try {
    await registerPlugins(app);
    app.mount(root);
    await vi.waitFor(() => expect(root.querySelector('[aria-label="Details zu „orders“ anzeigen"]')).toBeTruthy(), {
      timeout: 3000,
    });
    expect(document.documentElement.lang).toBe("de");
    expect(document.title).toContain("Testdaten");
    expect(root.textContent).toContain("Zeilen pro Seite");
    const status = root.querySelector<HTMLSelectElement>(".status select")!;
    status.value = BackupStatus.RUNNING;
    status.dispatchEvent(new Event("change"));
    await nextTick();
    const checkbox = root.querySelector<HTMLInputElement>("tbody input[type=checkbox]")!;
    checkbox.click();
    await nextTick();
    expect(root.textContent).toContain("1 ausgewählt");
    const picker = root.querySelector<HTMLSelectElement>("header select")!;
    expect(picker.labels?.[0].textContent).toContain("Sprache");
    picker.value = "en";
    picker.dispatchEvent(new Event("change"));
    await nextTick();
    expect(document.documentElement.lang).toBe("en");
    expect(document.title).toContain("Mock data");
    expect(localStorage.getItem("penelope.locale")).toBe("en");
    expect(root.textContent).toContain("Rows per page");
    expect(root.querySelector('[aria-label="Next page"]')).toBeTruthy();
    expect(root.textContent).toContain("1 selected");
    expect(status.value).toBe(BackupStatus.RUNNING);
    expect(checkbox.checked).toBe(true);
    expect(load).toHaveBeenCalledOnce();
  } finally {
    app.unmount();
    root.remove();
  }
});
