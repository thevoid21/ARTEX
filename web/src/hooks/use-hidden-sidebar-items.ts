"use client";

import * as React from "react";

import { getLocalStorageValue, setLocalStorageValue } from "@/lib/local-storage.client";
import {
  HIDDEN_SIDEBAR_ITEMS_KEY,
  parseHiddenSidebarItems,
  serializeHiddenSidebarItems,
} from "@/lib/sidebar-visibility";

// Browser-only preference (localStorage), like the chat send key: it never reaches the backend
// and does not follow the account to another browser.

// The storage event only fires in other tabs, so same-tab readers (the sidebar, while the
// settings page changes the value) are notified through this set.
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
  return getLocalStorageValue(HIDDEN_SIDEBAR_ITEMS_KEY) ?? "";
}

// No localStorage on the server: render everything first, then the stored choice applies after hydration.
function getServerSnapshot(): string {
  return "";
}

export function useHiddenSidebarItems(): ReadonlySet<string> {
  const raw = React.useSyncExternalStore(subscribe, getSnapshot, getServerSnapshot);
  return React.useMemo(() => new Set(parseHiddenSidebarItems(raw)), [raw]);
}

export function setHiddenSidebarItems(ids: Iterable<string>) {
  setLocalStorageValue(HIDDEN_SIDEBAR_ITEMS_KEY, serializeHiddenSidebarItems(ids));
  for (const listener of listeners) listener();
}

export function setSidebarItemHidden(id: string, hidden: boolean) {
  const next = new Set(parseHiddenSidebarItems(getSnapshot()));
  if (hidden) next.add(id);
  else next.delete(id);
  setHiddenSidebarItems(next);
}
