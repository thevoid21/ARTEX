import type { FindingStatus } from "@/lib/types";

// The reason an operator gives when they mark a finding with a status (today: False positive). Pure helpers only (no
// React), so the rules are unit tested. The server keeps the note with the finding and shows it to agents that read
// the finding; it clears the note when the status changes, and the helpers here mirror that for the optimistic UI.

// Same cap as the server (db.FindingStatusNoteMax), counted in characters, not UTF-16 units.
export const FINDING_STATUS_NOTE_MAX = 1000;

// Statuses that ask for a reason. The reason is optional everywhere; this only decides when the dialog opens.
export function statusAsksForNote(status: FindingStatus): boolean {
  return status === "false_positive";
}

// What the server will store for what the person typed: trimmed and cut at the cap.
export function normalizeStatusNote(raw: string): string {
  const trimmed = raw.trim();
  const chars = Array.from(trimmed);
  return chars.length > FINDING_STATUS_NOTE_MAX ? chars.slice(0, FINDING_STATUS_NOTE_MAX).join("").trim() : trimmed;
}

// The note a finding shows right after a status change. Moving to another status drops the old note (it explained the
// old verdict); staying on the same status keeps it unless a new note was typed. An empty note is "no note".
export function noteAfterStatusChange(
  current: { status: FindingStatus; status_note?: string },
  next: FindingStatus,
  typed: string | undefined,
): string | undefined {
  const note = typed === undefined ? undefined : normalizeStatusNote(typed);
  if (note !== undefined) return note === "" ? undefined : note;
  return next === current.status ? current.status_note : undefined;
}
