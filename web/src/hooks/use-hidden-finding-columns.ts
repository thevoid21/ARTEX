"use client";

import * as React from "react";

import {
  FINDING_COLUMNS,
  type FindingColumn,
  HIDDEN_FINDING_COLUMNS_KEY,
  parseHiddenFindingColumns,
  serializeHiddenFindingColumns,
} from "@/lib/finding-columns";
import { getLocalStorageValue, setLocalStorageValue } from "@/lib/local-storage.client";

// Browser-only preference (localStorage), like the sidebar items and the chat send key: it never reaches the backend
// and does not follow the account to another browser.

// The storage event only fires in other tabs, so same-tab readers are notified through this set.
const listeners = new Set<() => void>();

function subscribe(listener: () => void) {
  listeners.add(listener);
  window.addEventListener("storage", listener);
  return () => {
    listeners.delete(listener);
    window.removeEventListener("storage", listener);
  };
}

// Returns the raw string: a primitive, so useSyncExternalStore compares by value and cannot loop.
function getSnapshot(): string {
  return getLocalStorageValue(HIDDEN_FINDING_COLUMNS_KEY) ?? "";
}

// No localStorage on the server: render every column first, then the stored choice applies after hydration.
function getServerSnapshot(): string {
  return "";
}

export function useHiddenFindingColumns(): ReadonlySet<FindingColumn> {
  const raw = React.useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  return React.useMemo(() => new Set(parseHiddenFindingColumns(raw)), [raw]);
}

export function setHiddenFindingColumns(columns: Iterable<string>) {
  setLocalStorageValue(HIDDEN_FINDING_COLUMNS_KEY, serializeHiddenFindingColumns(columns));
  for (const listener of listeners) listener();
}

export function setFindingColumnHidden(column: FindingColumn, hidden: boolean) {
  const next = new Set(parseHiddenFindingColumns(getSnapshot()));
  if (hidden) next.add(column);
  else next.delete(column);
  setHiddenFindingColumns(next);
}

export function showAllFindingColumns() {
  setHiddenFindingColumns([]);
}

export { FINDING_COLUMNS };
