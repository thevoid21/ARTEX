"use client";

import { PanelLeftIcon } from "@/components/icons";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { setHiddenSidebarItems, setSidebarItemHidden, useHiddenSidebarItems } from "@/hooks/use-hidden-sidebar-items";
import { t } from "@/i18n";
import { ALWAYS_VISIBLE_SIDEBAR_ITEMS } from "@/lib/sidebar-visibility";
import { sidebarItems } from "@/navigation/sidebar/sidebar-items";

// Per-browser switches for which pages the sidebar lists. One row per page.
export function SidebarItemsCard() {
  const hidden = useHiddenSidebarItems();

  return (
    <Card className="mb-4 break-inside-avoid md:mb-6">
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <PanelLeftIcon className="size-4" />
          {t("Sidebar items")}
        </CardTitle>
        <CardDescription>
          {t(
            "Choose which pages appear in the sidebar. Hidden pages can still be opened through search or a direct link.",
          )}
          <br />
          {t("Saved in this browser only; it does not sync with the account.")}
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-col gap-4">
        {sidebarItems.map((group) => (
          <div key={group.id} className="flex flex-col gap-2">
            {group.label && <h3 className="font-medium text-muted-foreground text-xs uppercase">{group.label}</h3>}
            {group.items.map((item) => {
              const locked = ALWAYS_VISIBLE_SIDEBAR_ITEMS.includes(item.id);
              const Icon = item.icon;
              return (
                <div key={item.id} className="flex items-center justify-between gap-4">
                  <Label htmlFor={`sidebar-item-${item.id}`} className="flex items-center gap-2 font-normal text-sm">
                    {Icon && <Icon className="size-4 text-muted-foreground" />}
                    {item.title}
                    {locked && <span className="text-muted-foreground text-xs">· {t("Always shown")}</span>}
                  </Label>
                  <Switch
                    id={`sidebar-item-${item.id}`}
                    checked={locked || !hidden.has(item.id)}
                    disabled={locked}
                    onCheckedChange={(shown) => setSidebarItemHidden(item.id, !shown)}
                  />
                </div>
              );
            })}
          </div>
        ))}
        <div>
          <Button variant="outline" size="sm" disabled={hidden.size === 0} onClick={() => setHiddenSidebarItems([])}>
            {t("Show all")}
          </Button>
        </div>
      </CardContent>
    </Card>
  );
}
