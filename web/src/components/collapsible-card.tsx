"use client";

import type * as React from "react";

import { ChevronRightIcon } from "@/components/icons";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";

// A card whose body folds away. The title row is the toggle; `action` sits to its right and is NOT part of the toggle,
// so a button there (for example "Link traffic") does not fold the card. Closed by default: use it for long or
// secondary material that would otherwise push the main content down the page.
export function CollapsibleCard({
  title,
  summary,
  action,
  defaultOpen = false,
  children,
}: {
  title: React.ReactNode;
  /** Short muted text after the title, such as a count. */
  summary?: React.ReactNode;
  action?: React.ReactNode;
  defaultOpen?: boolean;
  children: React.ReactNode;
}) {
  return (
    <Collapsible defaultOpen={defaultOpen}>
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-center justify-between gap-2">
            <CollapsibleTrigger asChild>
              <button
                type="button"
                className="group flex min-w-0 items-center gap-2 rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring"
              >
                <ChevronRightIcon
                  className="size-4 shrink-0 text-muted-foreground transition-transform group-data-[state=open]:rotate-90"
                  aria-hidden="true"
                />
                <CardTitle className="text-sm">{title}</CardTitle>
                {summary ? <span className="text-muted-foreground text-sm">{summary}</span> : null}
              </button>
            </CollapsibleTrigger>
            {action}
          </div>
        </CardHeader>
        <CollapsibleContent>
          <CardContent className="flex flex-col gap-3">{children}</CardContent>
        </CollapsibleContent>
      </Card>
    </Collapsible>
  );
}
