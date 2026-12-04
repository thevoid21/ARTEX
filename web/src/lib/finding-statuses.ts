import type { FindingStatus } from "@/lib/types";

// The triage statuses a person can pick for a finding (row menu, bulk menu, filter, detail page, task tab).
//
// This is a display choice only. The backend still accepts every FindingStatus value, agents and the retest flow set
// their own (a passed retest sets "fixed"), and a finding that already carries a status left out of this list (for
// example "resolved" or a "fixed" set by a passed retest) keeps showing it: statusMeta() still has a label for every
// status. The values dropped here are "in_progress", "resolved", "fixed", "ignored" and "risk_accepted".
export const FINDING_STATUSES: FindingStatus[] = ["pending", "confirmed", "false_positive", "duplicate"];
