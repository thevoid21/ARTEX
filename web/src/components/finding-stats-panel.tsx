"use client";

import type * as React from "react";

import { BugIcon } from "@/components/icons";
import { Card } from "@/components/ui/card";
import { t } from "@/i18n";
import {
  percentOf,
  STAT_SEVERITIES,
  STAT_STATUSES,
  segmentWidths,
  severityCounts,
  statusCounts,
} from "@/lib/finding-stats";
import { statusMeta, type Tone, toneDot } from "@/lib/status";
import type { FindingStats, FindingStatus, Severity } from "@/lib/types";
import { cn } from "@/lib/utils";

// The count panel at the top of the Findings page: the total, then the same findings split two ways, by severity and by
// status. Each split is a proportional bar over a row of tiles (count and share). A tile is a filter shortcut: pressing
// it adds that value to the list's filter, pressing it again removes it, exactly like the filter dropdowns.

// The dot/bar color of a tone. Critical's tone is a solid white-on-rose badge, so its dot needs its own color here.
function barColor(tone: Tone): string {
  if (tone === "rose") return "bg-rose-600";
  if (tone === "neutral") return "bg-muted-foreground/50";
  return toneDot[tone];
}

interface Segment {
  key: string;
  label: string;
  tone: Tone;
  value: number;
  active?: boolean;
  onToggle?: () => void;
}

function StatGroup({ title, total, segments }: { title: string; total: number; segments: Segment[] }) {
  const widths = segmentWidths(segments.map((segment) => segment.value));
  const summary = segments.map((segment) => `${segment.label}: ${segment.value}`).join(", ");
  return (
    <section className="flex min-w-0 flex-col gap-3 p-4" aria-label={title}>
      <h2 className="font-medium text-muted-foreground text-xs">{title}</h2>
      <div role="img" aria-label={summary} className="flex h-2 gap-px overflow-hidden rounded-full bg-muted">
        {segments.map((segment, index) =>
          widths[index] > 0 ? (
            <div
              key={segment.key}
              className={cn("h-full", barColor(segment.tone))}
              style={{ width: `${widths[index]}%` }}
            />
          ) : null,
        )}
      </div>
      <div
        className="grid grid-cols-2 gap-1.5 sm:[grid-template-columns:repeat(var(--stat-cols),minmax(0,1fr))]"
        style={{ "--stat-cols": segments.length } as React.CSSProperties}
      >
        {segments.map((segment) => {
          const body = (
            <>
              <span className="flex items-center gap-1.5 text-muted-foreground text-xs">
                <span className={cn("size-2 shrink-0 rounded-full", barColor(segment.tone))} aria-hidden="true" />
                <span className="truncate" title={segment.label}>
                  {segment.label}
                </span>
              </span>
              <span className="flex items-baseline gap-1.5">
                <span
                  className={cn("font-semibold text-xl tabular-nums", segment.value === 0 && "text-muted-foreground")}
                >
                  {segment.value}
                </span>
                <span className="text-muted-foreground text-xs tabular-nums">{percentOf(segment.value, total)}%</span>
              </span>
            </>
          );
          const tile = "flex min-w-0 flex-col gap-0.5 rounded-lg border px-2.5 py-1.5 text-left";
          if (!segment.onToggle) {
            return (
              <div key={segment.key} className={cn(tile, "border-transparent")}>
                {body}
              </div>
            );
          }
          return (
            <button
              key={segment.key}
              type="button"
              aria-pressed={segment.active}
              onClick={segment.onToggle}
              className={cn(
                tile,
                "cursor-pointer outline-none transition-colors hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring",
                segment.active ? "border-foreground/30 bg-muted" : "border-transparent",
              )}
            >
              {body}
            </button>
          );
        })}
      </div>
    </section>
  );
}

export function FindingStatsPanel({
  stats,
  severityFilter,
  statusFilter,
  onSeverityToggle,
  onStatusToggle,
}: {
  stats: FindingStats;
  severityFilter: readonly Severity[];
  statusFilter: readonly FindingStatus[];
  // Omitted while the column that owns the filter is hidden: a filter nobody can see must not be switched on.
  onSeverityToggle?: (severity: Severity) => void;
  onStatusToggle?: (status: FindingStatus) => void;
}) {
  const severities = severityCounts(stats);
  const statuses = statusCounts(stats);
  const total = stats.total;

  const severitySegments: Segment[] = STAT_SEVERITIES.map((key) => ({
    key,
    label: statusMeta("severity", key).label,
    tone: statusMeta("severity", key).tone,
    value: severities[key],
    active: severityFilter.includes(key),
    onToggle: onSeverityToggle ? () => onSeverityToggle(key) : undefined,
  }));

  const statusSegments: Segment[] = STAT_STATUSES.map((key) => ({
    key,
    label: statusMeta("finding", key).label,
    tone: statusMeta("finding", key).tone,
    value: statuses[key],
    active: statusFilter.includes(key),
    onToggle: onStatusToggle ? () => onStatusToggle(key) : undefined,
  }));
  // Findings whose status is not one of the four (fixed by a passed retest, older triage values). Shown only when there
  // are some, so the tiles always add up to the total.
  if (statuses.other > 0) {
    statusSegments.push({ key: "other", label: t("Other"), tone: "neutral", value: statuses.other });
  }

  return (
    <Card className="gap-0 overflow-hidden py-0">
      <div className="grid divide-y lg:grid-cols-[10rem_minmax(0,1fr)_minmax(0,1.4fr)] lg:divide-x lg:divide-y-0">
        <section className="flex flex-col justify-center gap-1 p-4" aria-label={t("Total findings")}>
          <h2 className="font-medium text-muted-foreground text-xs">{t("Total findings")}</h2>
          <span className="flex items-center gap-2 font-semibold text-3xl tabular-nums">
            <BugIcon className="size-6 text-muted-foreground" aria-hidden="true" />
            {total}
          </span>
        </section>
        <StatGroup title={t("By severity")} total={total} segments={severitySegments} />
        <StatGroup title={t("By status")} total={total} segments={statusSegments} />
      </div>
    </Card>
  );
}
