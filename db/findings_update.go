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

// UpdateFindingFields changes the descriptive fields of one finding (name, vulnerability
// class, severity, summary, evidence text) in a single transaction and mirrors them onto the finding's
// exploration node, the copy agents and the per-task view read. It is what the agents'
// edit_finding tool calls; the HTTP PATCH keeps its own per-field setters.
//
// Only the fields that are set are touched, and a value equal to the stored one is not a
// change. Status is deliberately not here: it goes through SetFindingStatusWithNoteNotify
// so the push event, goal reopening and the lessons stay in one place.

// Limits for the descriptive fields. They are generous; they exist so a tool call cannot
// write a report into a field that is shown in a table cell.
const (
	FindingNameMax      = 200
	FindingVulnClassMax = 100
	FindingSummaryMax   = 2000
	// FindingEvidenceMax caps the evidence / PoC text (the "evidence" argument of report_finding).
	FindingEvidenceMax = 12000
	// FindingNoteMax caps counter-evidence and the confidence rationale (two optional notes).
	FindingNoteMax = 4000
	// FindingAssetsMax caps the affected assets of one finding.
	FindingAssetsMax = 200
)

// ErrFindingUpdateInvalid wraps every refusal of a bad value; the message is safe to show.
var ErrFindingUpdateInvalid = errors.New("invalid finding update")

// FindingFieldUpdate holds the new value of each field to change; nil leaves it as it is.
type FindingFieldUpdate struct {
	Name      *string
	VulnClass *string
	Severity  *string
	Summary   *string
	// Evidence is the finding's evidence / PoC text. Replacing it changes what the report was
	// written from, so it also bumps evidence_version (the report is then shown as out of date).
	Evidence *string
	// Counterevidence (what was tried and did not work) and ConfidenceRationale (why the conclusion
	// holds) are optional notes; an empty string clears them. They live on the finding row only.
	Counterevidence     *string
	ConfidenceRationale *string
	// AssetIDs replaces the finding's affected assets (an empty list means none). Every id must be
	// an existing asset. The finding's anchors on the exploration node are kept in step.
	AssetIDs *[]int64
}

// FindingFieldChange is one field that really changed.
type FindingFieldChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func (u FindingFieldUpdate) empty() bool {
	return u.Name == nil && u.VulnClass == nil && u.Severity == nil && u.Summary == nil && u.Evidence == nil &&
		u.Counterevidence == nil && u.ConfidenceRationale == nil && u.AssetIDs == nil
}

func invalidUpdate(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFindingUpdateInvalid, fmt.Sprintf(format, args...))
}

// UpdateFindingFields applies u to finding id. found=false means no finding has that id.
// changes lists only the fields whose value differs from the stored one, in a stable order.
func (d *DB) UpdateFindingFields(ctx context.Context, id int64, u FindingFieldUpdate) (found bool, changes []FindingFieldChange, err error) {
	if u.empty() {
		return false, nil, invalidUpdate("nothing to update: provide at least one of name, vulnclass, severity, summary, evidence, counterevidence, confidence_rationale, asset_ids")
	}
	tx, err := d.BeginTx(ctx, nil)
	if err != nil {
		return false, nil, err
	}
	defer tx.Rollback()

	var (
		nodeID                         sql.NullInt64
		curName, curClass, curSeverity string
		curSummary, curEvidence        string
		curCounter, curRationale       string
		curAssetsJSON                  string
	)
	scanErr := tx.QueryRowContext(ctx, `SELECT node_id, COALESCE(name,''), vulnclass, severity, summary, COALESCE(evidence,''),
		       COALESCE(counterevidence,''), COALESCE(confidence_rationale,''), COALESCE(asset_ids::text,'[]')
		FROM findings WHERE id=$1 FOR UPDATE`, id).Scan(&nodeID, &curName, &curClass, &curSeverity, &curSummary, &curEvidence, &curCounter, &curRationale, &curAssetsJSON)
	if scanErr == sql.ErrNoRows {
		return false, nil, nil
	}
	if scanErr != nil {
		return false, nil, scanErr
	}

	var (
		sets    []string
		args    []any
		payload = map[string]string{}
	)
	// col and key are constants, never input: they are interpolated into the statement.
	apply := func(col, label string, in *string, cur string, max int, allowEmpty bool) error {
		if in == nil {
			return nil
		}
		val := strings.TrimSpace(*in)
		if val == "" && !allowEmpty {
			return invalidUpdate("%s cannot be empty", label)
		}
		if len([]rune(val)) > max {
			return invalidUpdate("%s is too long (%d characters, at most %d)", label, len([]rune(val)), max)
		}
		if val == cur {
			return nil
		}
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s=$%d", col, len(args)))
		payload[col] = val
		changes = append(changes, FindingFieldChange{Field: label, From: cur, To: val})
		return nil
	}
	if err := apply("name", "name", u.Name, curName, FindingNameMax, false); err != nil {
		return true, nil, err
	}
	if err := apply("vulnclass", "vulnclass", u.VulnClass, curClass, FindingVulnClassMax, false); err != nil {
		return true, nil, err
	}
	if u.Severity != nil {
		sev := strings.ToLower(strings.TrimSpace(*u.Severity))
		if !ValidSeverity(sev) {
			return true, nil, invalidUpdate("severity must be one of critical, high, medium, low (got %q)", strings.TrimSpace(*u.Severity))
		}
		u.Severity = &sev
	}
	if err := apply("severity", "severity", u.Severity, curSeverity, 16, false); err != nil {
		return true, nil, err
	}
	if err := apply("summary", "summary", u.Summary, curSummary, FindingSummaryMax, false); err != nil {
		return true, nil, err
	}
	// The evidence text is long and is the proof behind the finding, so a change is reported by
	// size, not echoed back, and it makes the stored report out of date (evidence_version).
	var newEvidence *string
	if u.Evidence != nil {
		val := strings.TrimSpace(*u.Evidence)
		if val == "" {
			return true, nil, invalidUpdate("evidence cannot be empty")
		}
		if n := len([]rune(val)); n > FindingEvidenceMax {
			return true, nil, invalidUpdate("evidence is too long (%d characters, at most %d)", n, FindingEvidenceMax)
		}
		if val != curEvidence {
			newEvidence = &val
			args = append(args, val)
			sets = append(sets, fmt.Sprintf("evidence=$%d", len(args)), "evidence_version=evidence_version+1")
			changes = append(changes, FindingFieldChange{
				Field: "evidence",
				From:  fmt.Sprintf("%d characters", len([]rune(curEvidence))),
				To:    fmt.Sprintf("%d characters", len([]rune(val))),
			})
		}
	}
	// The two optional notes: stored on the row only, cleared by an empty string, reported by size.
	for _, n := range []struct {
		col, label string
		in         *string
		cur        string
	}{
		{"counterevidence", "counterevidence", u.Counterevidence, curCounter},
		{"confidence_rationale", "confidence_rationale", u.ConfidenceRationale, curRationale},
	} {
		if n.in == nil {
			continue
		}
		val := strings.TrimSpace(*n.in)
		if c := len([]rune(val)); c > FindingNoteMax {
			return true, nil, invalidUpdate("%s is too long (%d characters, at most %d)", n.label, c, FindingNoteMax)
		}
		if val == n.cur {
			continue
		}
		args = append(args, val)
		sets = append(sets, fmt.Sprintf("%s=$%d", n.col, len(args)))
		changes = append(changes, FindingFieldChange{
			Field: n.label,
			From:  fmt.Sprintf("%d characters", len([]rune(n.cur))),
			To:    fmt.Sprintf("%d characters", len([]rune(val))),
		})
	}

	// Affected assets: replace the set, after checking every id is a real asset.
	var newAssets []int64
	assetsChanged := false
	if u.AssetIDs != nil {
		seen := map[int64]bool{}
		ids := []int64{}
		for _, a := range *u.AssetIDs {
			if a <= 0 {
				return true, nil, invalidUpdate("asset_ids must be positive asset ids (got %d)", a)
			}
			if !seen[a] {
				seen[a] = true
				ids = append(ids, a)
			}
		}
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
		if len(ids) > FindingAssetsMax {
			return true, nil, invalidUpdate("too many assets (%d, at most %d)", len(ids), FindingAssetsMax)
		}
		if len(ids) > 0 {
			rows, err := tx.QueryContext(ctx, `SELECT id FROM assets WHERE id = ANY($1::bigint[])`, ids)
			if err != nil {
				return true, nil, err
			}
			found := map[int64]bool{}
			for rows.Next() {
				var aid int64
				if err := rows.Scan(&aid); err != nil {
					rows.Close()
					return true, nil, err
				}
				found[aid] = true
			}
			rows.Close()
			var missing []string
			for _, a := range ids {
				if !found[a] {
					missing = append(missing, fmt.Sprint(a))
				}
			}
			if len(missing) > 0 {
				return true, nil, invalidUpdate("unknown asset id(s) %s: asset_ids must be ids from list_assets", strings.Join(missing, ", "))
			}
		}
		var cur []int64
		_ = json.Unmarshal([]byte(curAssetsJSON), &cur)
		sort.Slice(cur, func(i, j int) bool { return cur[i] < cur[j] })
		same := len(cur) == len(ids)
		for i := 0; same && i < len(cur); i++ {
			same = cur[i] == ids[i]
		}
		if !same {
			raw, _ := json.Marshal(ids)
			args = append(args, string(raw))
			sets = append(sets, fmt.Sprintf("asset_ids=$%d::jsonb", len(args)))
			newAssets, assetsChanged = ids, true
			changes = append(changes, FindingFieldChange{Field: "asset_ids", From: fmt.Sprint(cur), To: fmt.Sprint(ids)})
		}
	}
	if len(sets) == 0 {
		return true, nil, nil // every value already matched
	}

	args = append(args, id)
	if _, err := tx.ExecContext(ctx, `UPDATE findings SET `+strings.Join(sets, ", ")+fmt.Sprintf(" WHERE id=$%d", len(args)), args...); err != nil {
		return true, nil, err
	}
	if nodeID.Valid {
		if len(payload) > 0 {
			raw, _ := json.Marshal(payload)
			if _, err := tx.ExecContext(ctx, `UPDATE exploration_nodes SET payload = payload || $1::jsonb WHERE id=$2`, string(raw), nodeID.Int64); err != nil {
				return true, nil, err
			}
		}
		if assetsChanged {
			if _, err := tx.ExecContext(ctx, `DELETE FROM exploration_anchors WHERE node_id=$1 AND NOT (asset_id = ANY($2::bigint[]))`, nodeID.Int64, newAssets); err != nil {
				return true, nil, err
			}
			if len(newAssets) > 0 {
				if _, err := tx.ExecContext(ctx, `INSERT INTO exploration_anchors(node_id, asset_id) SELECT $1, unnest($2::bigint[]) ON CONFLICT DO NOTHING`, nodeID.Int64, newAssets); err != nil {
					return true, nil, err
				}
			}
		}
		if newEvidence != nil {
			// The node keeps the text under evidence.poc (next to who recorded it).
			if _, err := tx.ExecContext(ctx, `UPDATE exploration_nodes
				SET payload = CASE WHEN jsonb_typeof(payload->'evidence')='object'
				                   THEN jsonb_set(payload,'{evidence,poc}',to_jsonb($1::text))
				                   ELSE jsonb_set(payload,'{evidence}',jsonb_build_object('poc',$1::text)) END
				WHERE id=$2`, *newEvidence, nodeID.Int64); err != nil {
				return true, nil, err
			}
		}
	}
	if err := tx.Commit(); err != nil {
		return true, nil, err
	}
	return true, changes, nil
}
