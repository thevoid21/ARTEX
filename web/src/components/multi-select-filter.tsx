"use client";

import * as React from "react";

import { CheckIcon, ChevronDownIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { t } from "@/i18n";
import { selectionSummary, toggleValue } from "@/lib/multi-select";
import { cn } from "@/lib/utils";

export interface MultiSelectOption {
  value: string;
  /** Plain text: shown on the button when chosen, and matched by the search box. */
  label: string;
  /** Optional richer content for the row in the list (a badge, a count). Falls back to `label`. */
  render?: React.ReactNode;
}

// A filter dropdown that can pick several values. The button reads as the placeholder when nothing is picked (no filter),
// as the one chosen label, or as a count. `value` is the picked values in option order; an empty list means no filter.
export function MultiSelectFilter({
  options,
  value,
  onChange,
  placeholder,
  ariaLabel,
  searchable = false,
  className,
  contentClassName,
}: {
  options: readonly MultiSelectOption[];
  value: readonly string[];
  onChange: (next: string[]) => void;
  /** Shown on the button while nothing is picked, for example "All statuses". */
  placeholder: string;
  ariaLabel: string;
  /** Adds a search box; use it for long lists. */
  searchable?: boolean;
  className?: string;
  contentClassName?: string;
}) {
  const [search, setSearch] = React.useState("");
  const labels = React.useMemo(() => new Map(options.map((option) => [option.value, option.label])), [options]);
  const optionValues = React.useMemo(() => options.map((option) => option.value), [options]);
  const picked = React.useMemo(() => new Set(value), [value]);
  const needle = search.trim().toLowerCase();
  const visible = needle ? options.filter((option) => option.label.toLowerCase().includes(needle)) : options;

  return (
    <Popover onOpenChange={(open) => !open && setSearch("")}>
      <PopoverTrigger asChild>
        <Button
          type="button"
          variant="outline"
          size="sm"
          aria-label={ariaLabel}
          className={cn("justify-between font-normal", value.length > 0 && "border-primary/50", className)}
        >
          <span className="truncate">
            {selectionSummary(value, labels, placeholder, (count) => t("{count} selected", { count }))}
          </span>
          <ChevronDownIcon className="text-muted-foreground" aria-hidden="true" />
        </Button>
      </PopoverTrigger>
      <PopoverContent align="start" className={cn("w-64 gap-0 p-0", contentClassName)}>
        {searchable && (
          <div className="border-b p-2">
            <Input
              value={search}
              onChange={(event) => setSearch(event.target.value)}
              placeholder={t("Search…")}
              aria-label={t("Search options")}
              className="h-7"
            />
          </div>
        )}
        <div role="listbox" aria-multiselectable="true" aria-label={ariaLabel} className="max-h-64 overflow-y-auto p-1">
          {visible.map((option) => {
            const checked = picked.has(option.value);
            return (
              <div
                key={option.value}
                role="option"
                aria-selected={checked}
                tabIndex={0}
                className="flex cursor-pointer items-center gap-2 rounded-md px-2 py-1.5 text-sm outline-none hover:bg-accent focus-visible:bg-accent"
                onClick={() => onChange(toggleValue(optionValues, value, option.value, !checked))}
                onKeyDown={(event) => {
                  if (event.key !== "Enter" && event.key !== " ") return;
                  event.preventDefault();
                  onChange(toggleValue(optionValues, value, option.value, !checked));
                }}
              >
                <Checkbox checked={checked} tabIndex={-1} aria-hidden="true" className="pointer-events-none" />
                <span className="min-w-0 flex-1 truncate">{option.render ?? option.label}</span>
                {checked && <CheckIcon className="size-3.5 text-muted-foreground" aria-hidden="true" />}
              </div>
            );
          })}
          {visible.length === 0 && (
            <p className="px-2 py-3 text-center text-muted-foreground text-xs">{t("No matching options.")}</p>
          )}
        </div>
        <div className="flex items-center justify-between border-t px-2 py-1.5">
          <span className="text-muted-foreground text-xs tabular-nums">
            {value.length > 0 ? t("{count} selected", { count: value.length }) : placeholder}
          </span>
          <Button type="button" variant="ghost" size="xs" disabled={value.length === 0} onClick={() => onChange([])}>
            {t("Clear")}
          </Button>
        </div>
      </PopoverContent>
    </Popover>
  );
}
