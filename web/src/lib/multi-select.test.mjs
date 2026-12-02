import {
  selectionFromStored,
  selectionFromToggleGroup,
  selectionSummary,
  toggleGroupValue,
  toggleValue,
} from "./multi-select.ts";
import assert from "node:assert/strict";
import test from "node:test";

const options = ["critical", "high", "medium", "low"];

test("toggling returns the selection in option order whatever order the user clicked", () => {
  let sel = [];
  sel = toggleValue(options, sel, "low", true);
  sel = toggleValue(options, sel, "critical", true);
  sel = toggleValue(options, sel, "medium", true);
  assert.deepEqual(sel, ["critical", "medium", "low"]);
  assert.deepEqual(toggleValue(options, sel, "medium", false), ["critical", "low"]);
});

test("toggling a value that is already in the right state changes nothing, and unknown values are dropped", () => {
  assert.deepEqual(toggleValue(options, ["high"], "high", true), ["high"]);
  assert.deepEqual(toggleValue(options, ["high"], "low", false), ["high"]);
  assert.deepEqual(toggleValue(options, ["gone", "high"], "low", true), ["high", "low"]);
});

test("the All button is lit exactly while nothing is selected", () => {
  assert.deepEqual(toggleGroupValue([]), ["all"]);
  assert.deepEqual(toggleGroupValue(["high", "low"]), ["high", "low"]);
});

test("pressing All clears the choices; pressing a choice while All is lit starts a selection", () => {
  assert.deepEqual(selectionFromToggleGroup(options, ["high", "low"], ["high", "low", "all"]), []);
  assert.deepEqual(selectionFromToggleGroup(options, [], ["all", "medium"]), ["medium"]);
});

test("adding and removing choices inside the group, and falling back to All on the last removal", () => {
  assert.deepEqual(selectionFromToggleGroup(options, ["high"], ["high", "critical"]), ["critical", "high"]);
  assert.deepEqual(selectionFromToggleGroup(options, ["critical", "high"], ["high"]), ["high"]);
  assert.deepEqual(selectionFromToggleGroup(options, ["high"], []), []);
});

test("a filter saved by an older version (one value) upgrades to a selection", () => {
  assert.deepEqual(selectionFromStored("all", options), []);
  assert.deepEqual(selectionFromStored("high", options), ["high"]);
  assert.deepEqual(selectionFromStored("resolved", options), []); // no longer an option
  assert.deepEqual(selectionFromStored(undefined, options), []);
  assert.deepEqual(selectionFromStored(42, options), []);
});

test("a saved list is accepted, cleaned, deduped and put in option order", () => {
  assert.deepEqual(selectionFromStored(["low", "critical", "low", "nope", 3, "all"], options), ["critical", "low"]);
  assert.deepEqual(selectionFromStored([], options), []);
});

test("without an allow-list every non-empty string is kept, in saved order", () => {
  assert.deepEqual(selectionFromStored("SQL Injection, blind"), ["SQL Injection, blind"]);
  assert.deepEqual(selectionFromStored(["XSS", "", "SQLi", "XSS", "all"]), ["XSS", "SQLi"]);
  assert.deepEqual(selectionFromStored("all"), []);
});

test("the button text is the placeholder, one label, or a count", () => {
  const labels = new Map([
    ["high", "High"],
    ["low", "Low"],
  ]);
  const count = (n) => `${n} selected`;
  assert.equal(selectionSummary([], labels, "All severities", count), "All severities");
  assert.equal(selectionSummary(["high"], labels, "All severities", count), "High");
  assert.equal(selectionSummary(["high", "low"], labels, "All severities", count), "2 selected");
  assert.equal(selectionSummary(["unknown"], labels, "All", count), "unknown");
});
