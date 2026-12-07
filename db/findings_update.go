package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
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
}

// FindingFieldChange is one field that really changed.
type FindingFieldChange struct {
	Field string `json:"field"`
	From  string `json:"from"`
	To    string `json:"to"`
}

func (u FindingFieldUpdate) empty() bool {
	return u.Name == nil && u.VulnClass == nil && u.Severity == nil && u.Summary == nil && u.Evidence == nil
}

func invalidUpdate(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrFindingUpdateInvalid, fmt.Sprintf(format, args...))
}

// UpdateFindingFields applies u to finding id. found=false means no finding has that id.
// changes lists only the fields whose value differs from the stored one, in a stable order.
func (d *DB) UpdateFindingFields(ctx context.Context, id int64, u FindingFieldUpdate) (found bool, changes []FindingFieldChange, err error) {
	if u.empty() {
		return false, nil, invalidUpdate("nothing to update: provide at least one of name, vulnclass, severity, summary, evidence")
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
	)
	scanErr := tx.QueryRowContext(ctx, `SELECT node_id, COALESCE(name,''), vulnclass, severity, summary, COALESCE(evidence,'')
		FROM findings WHERE id=$1 FOR UPDATE`, id).Scan(&nodeID, &curName, &curClass, &curSeverity, &curSummary, &curEvidence)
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
