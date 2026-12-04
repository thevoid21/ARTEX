import type { FindingStats } from "@/lib/types";

// Numbers behind the count panel at the top of the Findings page. Pure helpers only (no React), so they are unit
// tested. The server sends whole-table counts; everything derived from them (shares, bar widths, the "other" bucket)
// is computed here so it always adds up to what is shown.

// The statuses the panel counts, in display order. They match the statuses a person can choose (finding-statuses.ts).
export const STAT_STATUSES = ["pending", "confirmed", "false_positive", "duplicate"] as const;
export type StatStatus = (typeof STAT_STATUSES)[number];

export const STAT_SEVERITIES = ["critical", "high", "medium", "low"] as const;
export type StatSeverity = (typeof STAT_SEVERITIES)[number];

// A count the server did not send (an older server, or an archived task from before the field existed) is zero.
function count(value: number | undefined): number {
  return typeof value === "number" && Number.isFinite(value) && value > 0 ? value : 0;
}

// The share of the total, as a whole percent. Zero when there is nothing to divide by.
export function percentOf(value: number, total: number): number {
  if (!(total > 0) || !(value > 0)) return 0;
  return Math.round((value / total) * 100);
}

export function severityCounts(stats: FindingStats): Record<StatSeverity, number> {
  return {
    critical: count(stats.critical),
    high: count(stats.high),
    medium: count(stats.medium),
    low: count(stats.low),
  };
}

// Per-status counts plus "other": everything with a status the panel does not list (fixed, resolved, ignored, risk
// accepted, in progress, and archived findings whose status was never recorded). Never negative, so the four statuses
// and "other" add up to the total.
export function statusCounts(stats: FindingStats): Record<StatStatus, number> & { other: number } {
  const counts = {
    pending: count(stats.pending),
    confirmed: count(stats.confirmed),
    false_positive: count(stats.false_positive),
    duplicate: count(stats.duplicate),
  };
  const listed = counts.pending + counts.confirmed + counts.false_positive + counts.duplicate;
  return { ...counts, other: Math.max(0, count(stats.total) - listed) };
}

// Widths (percent of the bar) for segments that together fill it. A segment keeps its exact share; an empty bar is all
// zeros. The last non-empty segment takes the rounding remainder so the widths always sum to exactly 100.
export function segmentWidths(values: readonly number[]): number[] {
  const sum = values.reduce((acc, value) => acc + (value > 0 ? value : 0), 0);
  if (sum <= 0) return values.map(() => 0);
  const widths = values.map((value) => (value > 0 ? Math.round((value / sum) * 1000) / 10 : 0));
  const last = widths.map((width) => width > 0).lastIndexOf(true);
  const others = widths.reduce((acc, width, index) => (index === last ? acc : acc + width), 0);
  widths[last] = Math.round((100 - others) * 10) / 10;
  return widths;
}
