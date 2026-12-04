import { percentOf, segmentWidths, severityCounts, statusCounts } from "./finding-stats.ts";
import assert from "node:assert/strict";
import test from "node:test";

const stats = (patch) => ({
  total: 62,
  pending: 21,
  confirmed: 10,
  duplicate: 4,
  false_positive: 7,
  critical: 0,
  high: 21,
  medium: 15,
  low: 26,
  vulnclasses: [],
  tasks: [],
  ...patch,
});

test("percentOf rounds to a whole percent and is zero without a total", () => {
  assert.equal(percentOf(21, 62), 34);
  assert.equal(percentOf(1, 3), 33);
  assert.equal(percentOf(5, 0), 0);
  assert.equal(percentOf(0, 10), 0);
  assert.equal(percentOf(-3, 10), 0);
});

test("severity counts pass through and treat a missing value as zero", () => {
  assert.deepEqual(severityCounts(stats({})), { critical: 0, high: 21, medium: 15, low: 26 });
  assert.deepEqual(severityCounts(stats({ critical: undefined, low: Number.NaN })), {
    critical: 0,
    high: 21,
    medium: 15,
    low: 0,
  });
});

test("status counts add up to the total, the rest being 'other'", () => {
  assert.deepEqual(statusCounts(stats({})), {
    pending: 21,
    confirmed: 10,
    false_positive: 7,
    duplicate: 4,
    other: 20,
  });
  const c = statusCounts(stats({ total: 42, pending: 21, confirmed: 10, false_positive: 7, duplicate: 4 }));
  assert.equal(c.other, 0);
  assert.equal(c.pending + c.confirmed + c.false_positive + c.duplicate + c.other, 42);
});

test("'other' is never negative and an old server without the new fields still works", () => {
  assert.equal(statusCounts(stats({ total: 5 })).other, 0);
  const old = statusCounts({
    total: 8,
    pending: 3,
    critical: 1,
    high: 2,
    medium: 2,
    low: 3,
    vulnclasses: [],
    tasks: [],
  });
  assert.deepEqual(old, { pending: 3, confirmed: 0, false_positive: 0, duplicate: 0, other: 5 });
});

test("segment widths fill the bar exactly and keep empty segments at zero", () => {
  const widths = segmentWidths([21, 15, 26, 0]);
  assert.equal(widths[3], 0);
  assert.equal(Math.round(widths.reduce((a, b) => a + b, 0) * 10) / 10, 100);
  assert.deepEqual(
    segmentWidths([1, 1, 1]).map((w) => Math.round(w)),
    [33, 33, 33],
  );
  assert.equal(Math.round(segmentWidths([1, 1, 1]).reduce((a, b) => a + b, 0) * 10) / 10, 100);
  assert.deepEqual(segmentWidths([0, 0, 0]), [0, 0, 0]);
  assert.deepEqual(segmentWidths([]), []);
  assert.deepEqual(segmentWidths([7]), [100]);
});
