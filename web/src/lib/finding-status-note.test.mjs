import {
  FINDING_STATUS_NOTE_MAX,
  normalizeStatusNote,
  noteAfterStatusChange,
  statusAsksForNote,
} from "./finding-status-note.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("only False positive asks for a reason", () => {
  assert.equal(statusAsksForNote("false_positive"), true);
  for (const status of [
    "pending",
    "confirmed",
    "fixed",
    "duplicate",
    "ignored",
    "resolved",
    "risk_accepted",
    "in_progress",
  ]) {
    assert.equal(statusAsksForNote(status), false, status);
  }
});

test("normalize trims and caps in characters", () => {
  assert.equal(normalizeStatusNote("  same as #12 \n"), "same as #12");
  assert.equal(normalizeStatusNote("   "), "");
  const long = "é".repeat(FINDING_STATUS_NOTE_MAX + 40);
  assert.equal(Array.from(normalizeStatusNote(long)).length, FINDING_STATUS_NOTE_MAX);
  // An emoji is one character, even though it is two UTF-16 units.
  const emoji = "😀".repeat(FINDING_STATUS_NOTE_MAX + 5);
  assert.equal(Array.from(normalizeStatusNote(emoji)).length, FINDING_STATUS_NOTE_MAX);
});

test("a typed note replaces the old one; an empty one removes it", () => {
  const dup = { status: "duplicate", status_note: "old" };
  assert.equal(noteAfterStatusChange(dup, "duplicate", " new "), "new");
  assert.equal(noteAfterStatusChange(dup, "duplicate", ""), undefined);
  assert.equal(noteAfterStatusChange({ status: "pending" }, "duplicate", "dup of #3"), "dup of #3");
});

test("no typed note keeps the note on the same status and drops it on a different one", () => {
  const dup = { status: "duplicate", status_note: "old" };
  assert.equal(noteAfterStatusChange(dup, "duplicate", undefined), "old");
  assert.equal(noteAfterStatusChange(dup, "confirmed", undefined), undefined);
  assert.equal(noteAfterStatusChange({ status: "pending" }, "duplicate", undefined), undefined);
});
