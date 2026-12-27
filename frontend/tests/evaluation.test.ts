import { complianceSummary, formatCost, storageEstimate } from "@/helpers/evaluation";
import { BackupStrategy } from "@/models/api";
import { expect, it } from "vitest";

const snapshot = {
  strategy: BackupStrategy.SNAPSHOT,
  snapshot_options: { lifetime_in_days: 30, frequency_in_hours: 24 },
};
const mirror = { strategy: BackupStrategy.MIRROR, mirror_options: { lifetime_in_days: 30 } };
const example = { currency: "EUR", size_in_bytes: 100 * 2 ** 30 };

it("distinguishes a single retention estimate in days from a monthly series", () => {
  const price = storageEstimate(snapshot, [{ ...example, period: 30, cost: 18 }]);
  expect(price).toMatchObject({
    title: "Storage estimate",
    amount: "€18.00",
    transfer: "€2.00 – €5.00",
    size: "100 GiB",
    canChart: false,
  });
  expect(price.points[0].label).toBe("30 days");
  expect(storageEstimate(mirror, [{ ...example, period: 1, cost: 18 }]).title).toBe("Month 1 storage");
});

it("uses the last month's value in the API currency without rounding the chart data or changing the response", () => {
  const costs = [
    { ...example, period: 2, cost: 6.527, currency: "USD" },
    { ...example, period: 1, cost: 0.001, currency: "usd" },
  ];
  const forecast = storageEstimate(mirror, costs);
  expect(forecast.canChart).toBe(true);
  expect(forecast.title).toBe("Month 2 storage");
  expect(forecast.amount).toBe("$6.53");
  expect(forecast.transfer).toBeUndefined();
  expect(forecast.points.map(({ cost }) => cost)).toEqual([0.001, 6.527]);
  expect(forecast.points.map(({ amount }) => amount)).toEqual(["<$0.01", "$6.53"]);
  expect(costs[0].period).toBe(2);
});

it("separates zero prices and empty sources from missing data", () => {
  const empty = storageEstimate(mirror, [{ period: 1, currency: "EUR", size_in_bytes: 0, cost: 0 }]);
  expect(empty).toMatchObject({ amount: "€0.00", size: "0 B" });
  expect(empty.transfer).toBeUndefined();
  expect(storageEstimate(mirror, null).points).toEqual([]);
  expect(storageEstimate(mirror, [{}]).amount).toBeUndefined();
  expect(storageEstimate(mirror, [{}]).size).toBeUndefined();
  expect(storageEstimate(mirror, [{ size_in_bytes: 2 ** 29 }]).size).toBe("512 MiB");
  expect(storageEstimate(mirror, [{ ...example, cost: 0.1, size_in_bytes: 2 ** 20 }]).transfer).toBe("<€0.01");
  expect(storageEstimate(mirror, [{ size_in_bytes: 1.5 * 2 ** 40 }]).size).toBe("1.5 TiB");
  expect(formatCost(1000, "JPY")).toBe("¥1,000");
  expect(formatCost(1, "invalid")).toBe("1.00");
  expect(formatCost(Number.NaN, "EUR")).toBe("—");
});

it("uses a table for gaps, duplicates, unpriced periods and mixed currencies", () => {
  const start = { ...example, period: 1, cost: 1 };
  for (const point of [
    { ...start, period: 3 },
    start,
    { ...start, period: 2, cost: undefined },
    { ...start, period: 2, cost: Number.POSITIVE_INFINITY },
    { ...start, period: 2, currency: "USD" },
    { ...start, period: 2, currency: undefined },
    { ...start, period: undefined },
  ]) {
    const forecast = storageEstimate(mirror, [start, point]);
    expect(forecast.canChart).toBe(false);
    expect(forecast.points).toHaveLength(2);
  }
});

it("puts failures and missing verdicts first, preserving order within each group", () => {
  expect(complianceSummary(null).rows).toEqual([]);
  const checks = complianceSummary([
    { passed: true, description: "Encryption" },
    { field: "request.Project" },
    { passed: false, description: "Location", field: "target.region", details: "Same region" },
    { passed: false, description: "Writer", field: "policy.writer" },
    { passed: true, description: "Project" },
  ]);
  expect(checks).toMatchObject({ passed: 2, failed: 2, issues: 3 });
  expect(checks.rows.map(({ title }) => title)).toEqual(["Location", "Writer", "Check 2", "Encryption", "Project"]);
  expect(checks.rows[0]).toMatchObject({ status: "Failed", field: "the storage region", details: "Same region" });
  expect(checks.rows[1].field).toBe("policy.writer");
  expect(checks.rows[2].status).toBe("Unknown");
});
