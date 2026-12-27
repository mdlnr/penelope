import { formatDays, isDeleted } from "@/helpers/backups";
import { locale, t } from "@/i18n";
import { type Backup, BackupStatus, BackupStrategy, type DefaultService } from "@/models/api";
import { computed } from "vue";

type Costs = NonNullable<Awaited<ReturnType<typeof DefaultService.postBackupsCalculate>>["costs"]>;
type Checks = NonNullable<Awaited<ReturnType<typeof DefaultService.postBackupsCompliance>>["checks"]>;

export function estimateUnavailable(backup: Backup) {
  if (backup.status === BackupStatus.FINISHED) return "finished";
  if (isDeleted(backup)) return "deleted";
  if (backup.bigquery_options?.use_native_table_snapshots) return "native";
  return "";
}

export function formatCost(amount?: number, currency?: string) {
  if (amount == null || !Number.isFinite(amount)) return "—";
  const formatter = new Intl.NumberFormat(
    locale.value,
    currency && /^[a-z]{3}$/i.test(currency)
      ? { style: "currency", currency }
      : { minimumFractionDigits: 2, maximumFractionDigits: 2 },
  );
  const minimum = 10 ** -(formatter.resolvedOptions().maximumFractionDigits ?? 2);
  if (amount > 0 && amount < minimum) return "<" + formatter.format(minimum);
  return formatter.format(amount);
}

function formatSize(bytes: number) {
  const units = ["B", "KiB", "MiB", "GiB", "TiB", "PiB"];
  let unit = 0;
  while (bytes >= 1024 && unit < units.length - 1) {
    bytes /= 1024;
    unit++;
  }
  return bytes.toLocaleString(locale.value, { maximumFractionDigits: 2 }) + " " + units[unit];
}

// This range is a local approximation, separate from the API's storage figures.
function transferRange(bytes: number) {
  const gib = bytes / 2 ** 30;
  const low = formatCost(0.02 * gib, "EUR");
  const high = formatCost(0.05 * gib, "EUR");
  return low === high ? low : low + " – " + high;
}

// The calculator returns either a single snapshot retention period in days or a monthly series.
// The monthly values are displayed as supplied, never added up or extrapolated.
export function storageEstimate(backup: Backup, costs?: Costs | null) {
  const entries = (costs ?? []).filter(Boolean);
  const days =
    backup.strategy !== BackupStrategy.MIRROR && entries.length === 1
      ? backup.snapshot_options?.lifetime_in_days
      : undefined;
  const points = entries
    .map((point) => {
      const period = Number.isInteger(point.period) && (point.period ?? 0) > 0 ? point.period : undefined;
      const currency = point.currency && /^[a-z]{3}$/i.test(point.currency) ? point.currency.toUpperCase() : undefined;
      return {
        ...point,
        period,
        currency,
        amount: formatCost(point.cost, currency),
        label: days ? formatDays(days) : period == null ? t("cost.unknown") : t("cost.period", { period }),
      };
    })
    .sort((a, b) => (a.period ?? Infinity) - (b.period ?? Infinity));
  const last = points.at(-1);
  const bytes = last?.size_in_bytes;
  const size = bytes != null && Number.isFinite(bytes) && bytes >= 0 ? bytes : undefined;
  const currency = last?.currency;
  const canChart =
    points.length > 1 &&
    !!currency &&
    points.every(
      (point, index) =>
        point.currency === currency &&
        Number.isFinite(point.cost) &&
        point.period != null &&
        (index === 0 || point.period === (points[index - 1].period ?? 0) + 1),
    );
  return {
    points,
    canChart,
    currency,
    title: !days && last?.period != null ? t("cost.periodTitle", { period: last.period }) : t("cost.estimate"),
    amount: Number.isFinite(last?.cost) ? last?.amount : undefined,
    size: size != null ? formatSize(size) : undefined,
    transfer: size && points.every((point) => point.currency === "EUR") ? transferRange(size) : undefined,
  };
}

export type StorageEstimate = ReturnType<typeof storageEstimate>;

const fieldLabels = computed(
  () =>
    new Map([
      ["target.region", t("checks.region")],
      ["request.Project", t("checks.project")],
      ["request.Target", t("checks.target")],
      ["snapshot_options.frequency_in_hours", t("checks.interval")],
    ]),
);

// A missing result is not a failure or evidence of a pass.
function checkStatus(passed?: boolean): "passed" | "failed" | "unknown" {
  if (passed === true) return "passed";
  if (passed === false) return "failed";
  return "unknown";
}

export function complianceSummary(checks?: Checks | null) {
  const rows = (checks ?? []).filter(Boolean).map((check, index) => ({
    ...check,
    index,
    title: check.description?.trim() || t("checks.unnamed", { number: index + 1 }),
    field: check.field && (fieldLabels.value.get(check.field) ?? check.field),
    status: checkStatus(check.passed),
  }));
  const failed = rows.filter((row) => row.status === "failed");
  const unknown = rows.filter((row) => row.status === "unknown");
  const passed = rows.filter((row) => row.status === "passed");
  return {
    rows: [...failed, ...unknown, ...passed],
    passed: passed.length,
    failed: failed.length,
    issues: failed.length + unknown.length,
  };
}

export type ComplianceSummary = ReturnType<typeof complianceSummary>;
