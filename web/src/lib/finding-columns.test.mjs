import {
  FINDING_COLUMNS,
  findingTableColumnCount,
  parseHiddenFindingColumns,
  serializeHiddenFindingColumns,
} from "./finding-columns.ts";
import { FINDING_STATUSES } from "./finding-statuses.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("the status menu offers exactly the four statuses a person triages with", () => {
  assert.deepEqual(FINDING_STATUSES, ["pending", "confirmed", "false_positive", "duplicate"]);
  for (const dropped of ["in_progress", "resolved", "fixed", "ignored", "risk_accepted"]) {
    assert.ok(!FINDING_STATUSES.includes(dropped), `${dropped} should not be selectable`);
  }
});

test("parsing tolerates bad storage and keeps only known columns in menu order", () => {
  assert.deepEqual(parseHiddenFindingColumns(null), []);
  assert.deepEqual(parseHiddenFindingColumns(""), []);
  assert.deepEqual(parseHiddenFindingColumns("not json"), []);
  assert.deepEqual(parseHiddenFindingColumns('{"a":1}'), []);
  assert.deepEqual(parseHiddenFindingColumns('["time","nope",3,null,"task","time"]'), ["task", "time"]);
  // The Report column was removed; a saved choice that still names it is ignored.
  assert.deepEqual(parseHiddenFindingColumns('["report","time"]'), ["time"]);
});

test("serialize roundtrips, dedupes and drops unknown columns", () => {
  assert.equal(serializeHiddenFindingColumns(["time", "task", "time", "bogus", "report"]), '["task","time"]');
  assert.equal(serializeHiddenFindingColumns([]), "[]");
  assert.deepEqual(parseHiddenFindingColumns(serializeHiddenFindingColumns(FINDING_COLUMNS)), [...FINDING_COLUMNS]);
});

test("the rules no longer tie a filter to a column", async () => {
  // Hiding a column used to switch its filter off. Filters now stay on screen whichever columns are hidden, so the
  // module exports nothing that maps columns to filters.
  const rules = await import("./finding-columns.ts");
  assert.equal(rules.COLUMN_FILTER, undefined);
  assert.equal(rules.filtersToResetForHiddenColumns, undefined);
});

test("the table column count follows the visible columns and ignores the verification badge", () => {
  assert.equal(findingTableColumnCount(new Set()), 9);
  assert.equal(findingTableColumnCount(new Set(["time"])), 8);
  assert.equal(findingTableColumnCount(new Set(["status", "task", "time", "asset", "severity"])), 4);
  // verification is a badge inside the vulnerability cell, not a column
  assert.equal(findingTableColumnCount(new Set(["verification"])), 9);
});
