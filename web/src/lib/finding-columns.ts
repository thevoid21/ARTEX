// Which optional parts of the Findings table the user has hidden. Pure helpers only (no React, no storage) so they can
// be unit tested; the hook and the localStorage plumbing live in hooks/use-hidden-finding-columns.ts.
//
// Hiding is a display choice and nothing else: the data, the API, the filters and the engine are untouched. A filter
// never depends on a column: the search, the task filter, the sort and the count panel's tiles stay on screen whichever
// columns are hidden, so an active filter is always visible.

export const HIDDEN_FINDING_COLUMNS_KEY = "artex_findings_hidden_columns";

// Order here is the order of the "Columns" menu. "verification" is the verification badge under the vulnerability name
// rather than a table column of its own, so it is toggled the same way.
export const FINDING_COLUMNS = ["severity", "verification", "asset", "status", "task", "time"] as const;
export type FindingColumn = (typeof FINDING_COLUMNS)[number];

// Columns that really are table columns (everything except the verification badge).
const TABLE_COLUMNS: readonly FindingColumn[] = ["severity", "asset", "status", "task", "time"];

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
