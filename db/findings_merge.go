package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
)

// Merging and removing findings on behalf of an agent.
//
// report_finding already refuses a confident duplicate, but a duplicate that slipped
// through (different wording, found by two workers at once, registered before the
// check existed) used to be permanent: nothing could merge it and only a human could
// delete it. MergeFindings folds duplicates into one kept finding, RemoveFinding
// deletes one. Both run in a single evidence transaction, so a failure leaves nothing
// half-merged, and neither crosses a task boundary.

// MaxMergeFindings bounds one merge call. A larger cluster is merged in several calls,
// which keeps every result reviewable.
const MaxMergeFindings = 20

// mergeEvidenceCap bounds the evidence text copied from one merged finding into the
// kept one, so a merge of long write-ups cannot balloon a single row.
const mergeEvidenceCap = 8000

// ErrFindingMergeInvalid marks a merge or removal refused because of its inputs (not a
// database failure). The message is written for the agent that called the tool.
var ErrFindingMergeInvalid = errors.New("finding merge refused")

// MergedFinding identifies one finding that was merged into another or removed.
type MergedFinding struct {
	ID       int64  `json:"finding_id"`
	NodeID   int64  `json:"finding_node_id,omitempty"`
	Name     string `json:"name"`
	Severity string `json:"severity"`
}

// MergeFindingsResult reports what a merge moved into the kept finding.
type MergeFindingsResult struct {
	KeepID         int64           `json:"keep_finding_id"`
	KeepNodeID     int64           `json:"keep_finding_node_id"`
	Merged         []MergedFinding `json:"merged"`
	Severity       string          `json:"severity"`
	BindingsMoved  int             `json:"traffic_bindings_moved"`
	AssetsAdded    int             `json:"assets_added"`
	GoalProofMoved int             `json:"goal_proofs_moved"`
}

type mergeRow struct {
	id       int64
	taskID   sql.NullInt64
	nodeID   sql.NullInt64
	name     string
	severity string
	evidence string
	status   string
	assets   []int64
}

func mergeInvalid(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFindingMergeInvalid, fmt.Sprintf(format, args...))
}

func loadMergeRowTx(tx *sql.Tx, id int64) (*mergeRow, error) {
	var r mergeRow
	var assets string
	err := tx.QueryRow(`SELECT id, task_id, node_id, name, severity, evidence, status, asset_ids::text FROM findings WHERE id=$1`, id).
		Scan(&r.id, &r.taskID, &r.nodeID, &r.name, &r.severity, &r.evidence, &r.status, &assets)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, mergeInvalid("no finding with finding_id=%d (use the standalone finding_id from list_task_findings, not the exploration node id)", id)
	}
	if err != nil {
		return nil, err
	}
	_ = json.Unmarshal([]byte(assets), &r.assets)
	return &r, nil
}

func (r *mergeRow) label() string {
	if strings.TrimSpace(r.name) != "" {
		return r.name
	}
	return "finding"
}

func (r *mergeRow) view() MergedFinding {
	m := MergedFinding{ID: r.id, Name: r.name, Severity: r.severity}
	if r.nodeID.Valid {
		m.NodeID = r.nodeID.Int64
	}
	return m
}

func hasActiveRetestTx(tx *sql.Tx, findingID int64) (bool, error) {
	var active bool
	err := tx.QueryRow(`SELECT EXISTS(SELECT 1 FROM finding_retests WHERE finding_id=$1 AND status IN ('pending','running'))`, findingID).Scan(&active)
	return active, err
}

// lockFindingsInOrderTx takes the evidence lock of every finding in ascending id order,
// so two concurrent merges over overlapping sets cannot deadlock.
func lockFindingsInOrderTx(tx *sql.Tx, ids []int64) error {
	sorted := append([]int64(nil), ids...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	for _, id := range sorted {
		if err := LockFindingEvidenceTx(tx, id, nil); err != nil {
			if errors.Is(err, ErrFindingNotFound) {
				return mergeInvalid("no finding with finding_id=%d (use the standalone finding_id from list_task_findings, not the exploration node id)", id)
			}
			return err
		}
	}
	return nil
}

func mergeSeverityRank(s string) int {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "critical":
		return 4
	case "high":
		return 3
	case "medium":
		return 2
	case "low":
		return 1
	}
	return 0
}

func capMergeEvidence(s string) string {
	s = strings.TrimSpace(s)
	if len(s) <= mergeEvidenceCap {
		return s
	}
	cut := s[:mergeEvidenceCap]
	// Do not end in the middle of a multi-byte character.
	for len(cut) > 0 && cut[len(cut)-1]&0xC0 == 0x80 {
		cut = cut[:len(cut)-1]
	}
	return cut + "\n…[truncated]"
}

// normalizeMergeIDs drops duplicates, non-positive ids and the kept id itself,
// preserving the caller's order.
func normalizeMergeIDs(keepID int64, ids []int64) []int64 {
	seen := map[int64]bool{keepID: true}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id <= 0 || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// MergeFindings folds the findings in dupIDs into keepID and deletes them.
//
// Into the kept finding it moves: traffic bindings (existing ones are not duplicated),
// affected asset ids, the evidence text (appended under a "Merged from" heading, so the
// record shows what was folded in), finished retests, and the goals a merged finding
// had proved (so closing a goal does not depend on which duplicate won). The severity
// is raised to the highest of the group, never lowered. The kept finding's evidence
// version is bumped when bindings changed, which marks its report as out of date.
//
// It refuses: findings of different tasks, a kept finding already triaged as
// false_positive / duplicate / ignored, a finding with a retest in progress, and any id
// that does not exist.
func (d *DB) MergeFindings(ctx context.Context, keepID int64, dupIDs []int64, reason string) (*MergeFindingsResult, error) {
	if keepID <= 0 {
		return nil, mergeInvalid("keep_finding_id is required and must be the standalone finding_id")
	}
	dups := normalizeMergeIDs(keepID, dupIDs)
	if len(dups) == 0 {
		return nil, mergeInvalid("merge_finding_ids must contain at least one finding other than keep_finding_id")
	}
	if len(dups) > MaxMergeFindings {
		return nil, mergeInvalid("at most %d findings per merge (got %d); merge the rest in another call", MaxMergeFindings, len(dups))
	}
	reason = strings.TrimSpace(reason)

	var result *MergeFindingsResult
	err := d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := lockFindingsInOrderTx(tx, append([]int64{keepID}, dups...)); err != nil {
			return err
		}
		keep, err := loadMergeRowTx(tx, keepID)
		if err != nil {
			return err
		}
		if !keep.taskID.Valid {
			return mergeInvalid("finding %d no longer belongs to a task and cannot be merged", keepID)
		}
		if !keep.nodeID.Valid {
			return mergeInvalid("finding %d has no exploration node and cannot be the merge target", keepID)
		}
		if FindingStatusInvalidatesGoal(keep.status) {
			return mergeInvalid("finding %d is marked %q, so it cannot be the finding that is kept; keep an actionable finding", keepID, keep.status)
		}

		rows := make([]*mergeRow, 0, len(dups))
		for _, id := range dups {
			r, err := loadMergeRowTx(tx, id)
			if err != nil {
				return err
			}
			if !r.taskID.Valid || r.taskID.Int64 != keep.taskID.Int64 {
				return mergeInvalid("finding %d belongs to a different task than finding %d; findings can only be merged inside one task", id, keepID)
			}
			active, err := hasActiveRetestTx(tx, id)
			if err != nil {
				return err
			}
			if active {
				return mergeInvalid("finding %d has a retest in progress; wait for it to finish before merging", id)
			}
			rows = append(rows, r)
		}

		res := &MergeFindingsResult{KeepID: keepID, KeepNodeID: keep.nodeID.Int64, Merged: make([]MergedFinding, 0, len(rows))}
		evidence := keep.evidence
		severity := keep.severity
		assetSet := map[int64]bool{}
		for _, a := range keep.assets {
			assetSet[a] = true
		}
		assets := append([]int64(nil), keep.assets...)

		for _, r := range rows {
			// Traffic bindings, after the kept finding's own, in their original order.
			tag, err := tx.Exec(`INSERT INTO finding_traffic_bindings(finding_id,snapshot_id,role,note,position)
SELECT $1, b.snapshot_id, b.role, b.note,
       (SELECT COALESCE(MAX(position)+1,0) FROM finding_traffic_bindings WHERE finding_id=$1) + row_number() OVER (ORDER BY b.position, b.id) - 1
FROM finding_traffic_bindings b WHERE b.finding_id=$2
ON CONFLICT(finding_id,snapshot_id) DO NOTHING`, keepID, r.id)
			if err != nil {
				return err
			}
			n, _ := tag.RowsAffected()
			res.BindingsMoved += int(n)

			// Finished retests keep their history under the surviving finding.
			if _, err := tx.Exec(`UPDATE finding_retests SET finding_id=$1 WHERE finding_id=$2`, keepID, r.id); err != nil {
				return err
			}

			// Goals this duplicate proved stay proved by the kept finding.
			if r.nodeID.Valid {
				tag, err := tx.Exec(`INSERT INTO exploration_edges(exploration_id,src_id,dst_id,rel)
SELECT exploration_id, $1, dst_id, rel FROM exploration_edges WHERE src_id=$2 AND rel='proves'
ON CONFLICT DO NOTHING`, keep.nodeID.Int64, r.nodeID.Int64)
				if err != nil {
					return err
				}
				n, _ := tag.RowsAffected()
				res.GoalProofMoved += int(n)
			}

			for _, a := range r.assets {
				if !assetSet[a] {
					assetSet[a] = true
					assets = append(assets, a)
					res.AssetsAdded++
				}
			}
			if mergeSeverityRank(r.severity) > mergeSeverityRank(severity) {
				severity = r.severity
			}
			if body := capMergeEvidence(r.evidence); body != "" {
				evidence = strings.TrimRight(evidence, "\n") + fmt.Sprintf("\n\n--- Merged from duplicate finding #%d: %s [%s] ---\n%s", r.id, r.label(), r.severity, body)
			} else {
				evidence = strings.TrimRight(evidence, "\n") + fmt.Sprintf("\n\n--- Merged from duplicate finding #%d: %s [%s] (no evidence text) ---", r.id, r.label(), r.severity)
			}

			if _, err := tx.Exec(`DELETE FROM findings WHERE id=$1`, r.id); err != nil {
				return err
			}
			if r.nodeID.Valid {
				if _, err := tx.Exec(`DELETE FROM exploration_nodes WHERE id=$1 AND kind='finding'`, r.nodeID.Int64); err != nil {
					return err
				}
			}
			res.Merged = append(res.Merged, r.view())
		}
		if reason != "" {
			evidence = strings.TrimRight(evidence, "\n") + "\n\n[merge note] " + reason
		}

		sort.Slice(assets, func(i, j int) bool { return assets[i] < assets[j] })
		assetsJSON, err := json.Marshal(assets)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE findings SET evidence=$2, asset_ids=$3::jsonb, severity=$4 WHERE id=$1`, keepID, evidence, string(assetsJSON), severity); err != nil {
			return err
		}
		// The exploration node is what agents read; keep it in step with the row.
		if _, err := tx.Exec(`UPDATE exploration_nodes
SET payload = CASE WHEN jsonb_typeof(payload->'evidence')='object'
                   THEN jsonb_set(jsonb_set(payload,'{severity}',to_jsonb($1::text)),'{evidence,poc}',to_jsonb($2::text))
                   ELSE jsonb_set(payload,'{severity}',to_jsonb($1::text)) END
WHERE id=$3`, severity, evidence, keep.nodeID.Int64); err != nil {
			return err
		}
		if res.BindingsMoved > 0 {
			if err := bumpEvidenceVersionTx(tx, keepID); err != nil {
				return err
			}
		}
		res.Severity = severity
		result = res
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

// RemoveFinding deletes one finding and its exploration node on behalf of an agent.
//
// Unlike DeleteFinding (the human delete button) it first reopens any goal that this
// finding alone proved, so a goal is never left marked met by evidence that no longer
// exists, and it refuses while a retest is in progress. Goals that another valid
// finding also proves stay met.
func (d *DB) RemoveFinding(ctx context.Context, id int64) (*MergedFinding, error) {
	if id <= 0 {
		return nil, mergeInvalid("finding_id is required and must be the standalone finding_id")
	}
	var removed *MergedFinding
	err := d.WithEvidenceTx(ctx, func(tx *sql.Tx) error {
		if err := lockFindingsInOrderTx(tx, []int64{id}); err != nil {
			return err
		}
		r, err := loadMergeRowTx(tx, id)
		if err != nil {
			return err
		}
		active, err := hasActiveRetestTx(tx, id)
		if err != nil {
			return err
		}
		if active {
			return mergeInvalid("finding %d has a retest in progress; wait for it to finish before deleting", id)
		}
		if r.nodeID.Valid {
			if err := reopenGoalsProvedByNodeTx(ctx, tx, r.nodeID.Int64); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(`DELETE FROM findings WHERE id=$1`, id); err != nil {
			return err
		}
		if r.nodeID.Valid {
			if _, err := tx.Exec(`DELETE FROM exploration_nodes WHERE id=$1 AND kind='finding'`, r.nodeID.Int64); err != nil {
				return err
			}
		}
		v := r.view()
		removed = &v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return removed, nil
}
