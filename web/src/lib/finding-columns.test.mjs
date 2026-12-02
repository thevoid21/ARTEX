import {
  COLUMN_FILTER,
  FINDING_COLUMNS,
  filtersToResetForHiddenColumns,
  findingTableColumnCount,
  parseHiddenFindingColumns,
  serializeHiddenFindingColumns,
} from "./finding-columns.ts";
import { FINDING_STATUSES } from "./finding-statuses.ts";
import assert from "node:assert/strict";
import test from "node:test";

const none = { severity: [], verificationStatus: [], status: [], reportState: [], task: [] };

test("the status menu offers exactly the five statuses a person triages with", () => {
  assert.deepEqual(FINDING_STATUSES, ["pending", "confirmed", "fixed", "false_positive", "duplicate"]);
  for (const dropped of ["in_progress", "resolved", "ignored", "risk_accepted"]) {
    assert.ok(!FINDING_STATUSES.includes(dropped), `${dropped} should not be selectable`);
  }
});

test("parsing tolerates bad storage and keeps only known columns in menu order", () => {
  assert.deepEqual(parseHiddenFindingColumns(null), []);
  assert.deepEqual(parseHiddenFindingColumns(""), []);
  assert.deepEqual(parseHiddenFindingColumns("not json"), []);
  assert.deepEqual(parseHiddenFindingColumns('{"a":1}'), []);
  assert.deepEqual(parseHiddenFindingColumns('["time","nope",3,null,"report","time"]'), ["report", "time"]);
});

test("serialize roundtrips, dedupes and drops unknown columns", () => {
  assert.equal(serializeHiddenFindingColumns(["time", "report", "time", "bogus"]), '["report","time"]');
  assert.equal(serializeHiddenFindingColumns([]), "[]");
  assert.deepEqual(parseHiddenFindingColumns(serializeHiddenFindingColumns(FINDING_COLUMNS)), [...FINDING_COLUMNS]);
});

test("every filter belongs to a column that exists, and each column owns at most one filter", () => {
  const seen = new Set();
  for (const [column, key] of Object.entries(COLUMN_FILTER)) {
    assert.ok(FINDING_COLUMNS.includes(column), `${column} is not a known column`);
    assert.ok(!seen.has(key), `${key} is owned by two columns`);
    seen.add(key);
  }
});

test("hiding the Report column removes its filter; hiding Status removes the status filter", () => {
  const filters = { ...none, reportState: ["submitted"], status: ["confirmed", "pending"], severity: ["high"] };
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["report"]), filters), { reportState: [] });
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["status"]), filters), { status: [] });
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["report", "status"]), filters), {
    reportState: [],
    status: [],
  });
});

test("a filter holding several values is cleared as a whole when its column is hidden", () => {
  const filters = { ...none, severity: ["critical", "high", "medium"] };
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["severity"]), filters), { severity: [] });
});

test("a hidden column whose filter is already off, or that owns no filter, changes nothing", () => {
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["report"]), none), {});
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["asset", "time"]), { ...none, severity: ["high"] }), {});
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(), { ...none, status: ["pending"] }), {});
});

test("filters of columns that stay visible are left alone", () => {
  const filters = { ...none, severity: ["critical"], task: ["7", "9"], verificationStatus: ["verified"] };
  assert.deepEqual(filtersToResetForHiddenColumns(new Set(["verification"]), filters), { verificationStatus: [] });
});

test("the table column count follows the visible columns and ignores the verification badge", () => {
  assert.equal(findingTableColumnCount(new Set()), 10);
  assert.equal(findingTableColumnCount(new Set(["report"])), 9);
  assert.equal(findingTableColumnCount(new Set(["report", "status", "task", "time", "asset", "severity"])), 4);
  // verification is a badge inside the vulnerability cell, not a column
  assert.equal(findingTableColumnCount(new Set(["verification"])), 10);
});
