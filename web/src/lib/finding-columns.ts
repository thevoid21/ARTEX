// Which optional parts of the Findings table the user has hidden. Pure helpers only (no React, no storage) so they can
// be unit tested; the hook and the localStorage plumbing live in hooks/use-hidden-finding-columns.ts.
//
// Hiding is a display choice and nothing else: the data, the API and the engine are untouched. The one rule that matters
// is that a hidden column must not leave a filter silently active, because a filter nobody can see would hide rows
// with no way to tell why. filtersToResetForHiddenColumns() is that rule.

export const HIDDEN_FINDING_COLUMNS_KEY = "artex_findings_hidden_columns";

// Order here is the order of the "Columns" menu. "verification" is the verification badge under the vulnerability name
// rather than a table column of its own, but it has its own filter, so it is toggled the same way.
export const FINDING_COLUMNS = ["severity", "verification", "asset", "status", "report", "task", "time"] as const;
export type FindingColumn = (typeof FINDING_COLUMNS)[number];

// The filter state key each column owns. A column without an entry has no filter.
export type FindingFilterKey = "severity" | "verificationStatus" | "status" | "reportState" | "task";
export const COLUMN_FILTER: Partial<Record<FindingColumn, FindingFilterKey>> = {
  severity: "severity",
  verification: "verificationStatus",
  status: "status",
  report: "reportState",
  task: "task",
};

// Columns that really are table columns (everything except the verification badge).
const TABLE_COLUMNS: readonly FindingColumn[] = ["severity", "asset", "status", "report", "task", "time"];

// Always shown: the selection checkbox, the expand chevron, the vulnerability name and the actions.
const FIXED_TABLE_COLUMNS = 4;

export function parseHiddenFindingColumns(raw: string | null): FindingColumn[] {
  if (!raw) return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) return [];
  const wanted = new Set(parsed.filter((id): id is string => typeof id === "string"));
  return FINDING_COLUMNS.filter((column) => wanted.has(column));
}

export function serializeHiddenFindingColumns(columns: Iterable<string>): string {
  return JSON.stringify(parseHiddenFindingColumns(JSON.stringify([...columns])));
}

// How many <td> a table row has with these columns hidden; the expanded row and the empty row span this many.
export function findingTableColumnCount(hidden: ReadonlySet<FindingColumn>): number {
  return FIXED_TABLE_COLUMNS + TABLE_COLUMNS.filter((column) => !hidden.has(column)).length;
}

// The filter changes needed so no hidden column keeps a filter on. A list filter is "on" while it holds at least one
// value; only the ones that are both owned by a hidden column and currently narrowing the list are returned, each
// reset to an empty list (no filter).
export function filtersToResetForHiddenColumns(
  hidden: ReadonlySet<FindingColumn>,
  filters: Record<FindingFilterKey, readonly string[]>,
): Partial<Record<FindingFilterKey, never[]>> {
  const patch: Partial<Record<FindingFilterKey, never[]>> = {};
  for (const column of hidden) {
    const key = COLUMN_FILTER[column];
    if (key && filters[key].length > 0) patch[key] = [];
  }
  return patch;
}
