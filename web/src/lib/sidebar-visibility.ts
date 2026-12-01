import type { NavGroup, NavMainItem } from "@/navigation/sidebar/sidebar-items";

// Which sidebar entries the user has hidden. Pure helpers only (no React, no storage) so
// they can be unit tested; the hook and the localStorage plumbing live in
// hooks/use-hidden-sidebar-items.ts.
//
// Hiding is cosmetic: the pages still exist and stay reachable through search and direct links.

export const HIDDEN_SIDEBAR_ITEMS_KEY = "artex_sidebar_hidden_items";

// Entries that can never be hidden. System Settings is where the toggles live, so hiding it
// would lock the user out of undoing the change.
export const ALWAYS_VISIBLE_SIDEBAR_ITEMS: readonly string[] = ["settings"];

export function parseHiddenSidebarItems(raw: string | null): string[] {
  if (!raw) return [];
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return [];
  }
  if (!Array.isArray(parsed)) return [];
  const ids = parsed.filter((id): id is string => typeof id === "string" && !ALWAYS_VISIBLE_SIDEBAR_ITEMS.includes(id));
  return [...new Set(ids)].sort();
}

export function serializeHiddenSidebarItems(ids: Iterable<string>): string {
  return JSON.stringify(parseHiddenSidebarItems(JSON.stringify([...ids])));
}

function withoutHiddenChildren(item: NavMainItem, hidden: ReadonlySet<string>): NavMainItem | null {
  if (hidden.has(item.id)) return null;
  if (!item.subItems) return item;
  const subItems = item.subItems.filter((sub) => !hidden.has(sub.id));
  // A parent whose children are all hidden would be an empty, unclickable heading.
  return subItems.length ? { ...item, subItems } : null;
}

export function filterSidebarGroups(groups: readonly NavGroup[], hidden: ReadonlySet<string>): NavGroup[] {
  if (hidden.size === 0) return [...groups];
  return groups
    .map((group) => ({
      ...group,
      items: group.items.flatMap((item) => withoutHiddenChildren(item, hidden) ?? []),
    }))
    .filter((group) => group.items.length > 0);
}
