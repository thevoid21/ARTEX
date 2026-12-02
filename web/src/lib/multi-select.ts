// Selection logic for the list filters that accept several values. Pure helpers only (no React), so the rules are unit
// tested. A selection is a list of values; an empty list means "no filter" (everything matches).

// Add or remove one value, returning the selection in OPTION order. A stable order matters: the selection is part of the
// request, so the same set of choices must always produce the same request however the user clicked them. Values that
// are not among the options are dropped.
export function toggleValue(
  options: readonly string[],
  current: readonly string[],
  value: string,
  checked: boolean,
): string[] {
  const next = new Set(current);
  if (checked) next.add(value);
  else next.delete(value);
  return options.filter((option) => next.has(option));
}

// A button group with an "All" button next to the real choices. "All" is lit exactly while nothing is selected.
export const ALL_TOGGLE = "all";

// What the group should show as pressed for a selection.
export function toggleGroupValue(selected: readonly string[]): string[] {
  return selected.length === 0 ? [ALL_TOGGLE] : [...selected];
}

// The selection after the group reports its new pressed set. Pressing "All" clears the choices; pressing a real choice
// while "All" was lit starts a selection from just that choice; un-pressing the last choice falls back to "All".
export function selectionFromToggleGroup(
  options: readonly string[],
  previous: readonly string[],
  pressed: readonly string[],
): string[] {
  const hadSelection = previous.length > 0;
  if (pressed.includes(ALL_TOGGLE) && hadSelection) return [];
  const real = pressed.filter((value) => value !== ALL_TOGGLE);
  return options.filter((option) => real.includes(option));
}

// Upgrade a value saved by an older version, which kept ONE value ("all" or a single choice), to a selection.
// A list is accepted as is. Anything not allowed (a status that no longer exists, junk) is dropped; with no allow-list
// every non-empty string is kept. The result is in allow-list order when there is one, without duplicates.
export function selectionFromStored(raw: unknown, allowed?: readonly string[]): string[] {
  const candidates = Array.isArray(raw) ? raw : typeof raw === "string" ? [raw] : [];
  const unique: string[] = [];
  for (const value of candidates) {
    if (typeof value !== "string" || value === "" || value === ALL_TOGGLE || unique.includes(value)) continue;
    if (allowed && !allowed.includes(value)) continue;
    unique.push(value);
  }
  return allowed ? allowed.filter((option) => unique.includes(option)) : unique;
}

// The text on a multi-select button: the placeholder when nothing is selected, the choice's label when one is, and a
// count when several are.
export function selectionSummary(
  selected: readonly string[],
  labels: ReadonlyMap<string, string>,
  placeholder: string,
  countLabel: (count: number) => string,
): string {
  if (selected.length === 0) return placeholder;
  if (selected.length === 1) return labels.get(selected[0]) ?? selected[0];
  return countLabel(selected.length);
}
