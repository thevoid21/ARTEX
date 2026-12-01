import {
  ALWAYS_VISIBLE_SIDEBAR_ITEMS,
  filterSidebarGroups,
  parseHiddenSidebarItems,
  serializeHiddenSidebarItems,
} from "./sidebar-visibility.ts";
import assert from "node:assert/strict";
import test from "node:test";

const groups = [
  {
    id: 1,
    label: "Functions",
    items: [
      { id: "dashboard", title: "Dashboard", url: "/dashboard" },
      { id: "tasks", title: "Tasks", url: "/function/tasks" },
    ],
  },
  {
    id: 2,
    label: "System",
    items: [
      { id: "llm", title: "LLM", url: "/system/llm" },
      {
        id: "intercept",
        title: "Interception",
        subItems: [
          { id: "rules", title: "Rules", url: "/system/intercept" },
          { id: "approvals", title: "Approvals", url: "/system/intercept/approvals" },
        ],
      },
      { id: "settings", title: "System Settings", url: "/system/settings" },
    ],
  },
];

const ids = (result) => result.map((group) => group.items.map((item) => item.id));

test("nothing hidden keeps every group and item", () => {
  assert.deepEqual(ids(filterSidebarGroups(groups, new Set())), [
    ["dashboard", "tasks"],
    ["llm", "intercept", "settings"],
  ]);
});

test("hidden items are removed and the input is not mutated", () => {
  const result = filterSidebarGroups(groups, new Set(["tasks", "llm"]));
  assert.deepEqual(ids(result), [["dashboard"], ["intercept", "settings"]]);
  assert.equal(groups[0].items.length, 2);
});

test("a group with every item hidden disappears", () => {
  const result = filterSidebarGroups(groups, new Set(["dashboard", "tasks"]));
  assert.deepEqual(
    result.map((group) => group.id),
    [2],
  );
});

test("hiding a sub-item keeps the parent; hiding all sub-items or the parent removes it", () => {
  const one = filterSidebarGroups(groups, new Set(["approvals"]));
  assert.deepEqual(
    one[1].items.find((item) => item.id === "intercept").subItems.map((sub) => sub.id),
    ["rules"],
  );
  assert.ok(!ids(filterSidebarGroups(groups, new Set(["rules", "approvals"])))[1].includes("intercept"));
  assert.ok(!ids(filterSidebarGroups(groups, new Set(["intercept"])))[1].includes("intercept"));
});

test("parsing tolerates bad storage and can never hide the settings entry", () => {
  assert.deepEqual(parseHiddenSidebarItems(null), []);
  assert.deepEqual(parseHiddenSidebarItems(""), []);
  assert.deepEqual(parseHiddenSidebarItems("not json"), []);
  assert.deepEqual(parseHiddenSidebarItems('{"a":1}'), []);
  assert.deepEqual(parseHiddenSidebarItems('["tasks", 3, null, "tasks", "chat"]'), ["chat", "tasks"]);
  assert.deepEqual(ALWAYS_VISIBLE_SIDEBAR_ITEMS, ["settings"]);
  assert.deepEqual(parseHiddenSidebarItems('["settings","tasks"]'), ["tasks"]);
});

test("serialize roundtrips, sorts and drops always-visible entries", () => {
  const raw = serializeHiddenSidebarItems(new Set(["tasks", "chat", "settings"]));
  assert.equal(raw, '["chat","tasks"]');
  assert.deepEqual(parseHiddenSidebarItems(raw), ["chat", "tasks"]);
  assert.equal(serializeHiddenSidebarItems([]), "[]");
});
