package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/Autumn-27/artex/db"
)

func patchNoteBody(t *testing.T, s *Server, fid int64, body string) (int, map[string]any) {
	t.Helper()
	w := retestRequest(s.patchFinding, "PATCH", fid, body)
	var out map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

// The reason typed when marking a finding a duplicate rides on the status update, can be
// edited on its own, and disappears when the status moves on.
func TestPatchFindingStatusNote(t *testing.T) {
	s, fid := newRetestServer(t)

	code, out := patchNoteBody(t, s, fid, `{"status":"duplicate","status_note":"  same root cause as #12  "}`)
	if code != http.StatusOK || out["status"] != "duplicate" || out["status_note"] != "same root cause as #12" {
		t.Fatalf("mark duplicate with a reason: %d %v", code, out)
	}

	// A reason on its own belongs to the current status; the status is untouched.
	code, out = patchNoteBody(t, s, fid, `{"status_note":"same root cause as #12, also fixed together"}`)
	if code != http.StatusOK || out["status"] != "duplicate" || out["status_note"] != "same root cause as #12, also fixed together" {
		t.Fatalf("edit the reason only: %d %v", code, out)
	}

	// Resubmitting the status without status_note keeps the reason.
	code, out = patchNoteBody(t, s, fid, `{"status":"duplicate"}`)
	if code != http.StatusOK || out["status_note"] != "same root cause as #12, also fixed together" {
		t.Fatalf("resubmitting the status dropped the reason: %d %v", code, out)
	}

	// An empty string removes it.
	code, out = patchNoteBody(t, s, fid, `{"status_note":""}`)
	if _, has := out["status_note"]; code != http.StatusOK || has {
		t.Fatalf("clear the reason: %d %v", code, out)
	}

	// Moving to another status drops a reason that explained the old one.
	if code, _ = patchNoteBody(t, s, fid, `{"status":"duplicate","status_note":"again"}`); code != http.StatusOK {
		t.Fatalf("set again: %d", code)
	}
	code, out = patchNoteBody(t, s, fid, `{"status":"confirmed"}`)
	if _, has := out["status_note"]; code != http.StatusOK || has || out["status"] != "confirmed" {
		t.Fatalf("status change kept the old reason: %d %v", code, out)
	}

	if code, _ = patchNoteBody(t, s, 999999999, `{"status_note":"x"}`); code != http.StatusNotFound {
		t.Fatalf("unknown finding: %d, want 404", code)
	}
	if code, _ = patchNoteBody(t, s, fid, `{}`); code != http.StatusBadRequest {
		t.Fatalf("empty patch: %d, want 400", code)
	}
}

func TestBulkFindingStatusAppliesOneReason(t *testing.T) {
	s, fid := newRetestServer(t)
	body := `{"ids":[` + strconv.FormatInt(fid, 10) + `],"status":"duplicate","status_note":"scanner noise"}`
	r := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
	w := httptest.NewRecorder()
	s.bulkPatchFindingStatus(w, r)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"updated":1`) {
		t.Fatalf("bulk with a reason: %d %s", w.Code, w.Body)
	}
	if f, err := s.m.pg.GetFinding(fid); err != nil || f == nil || f.Status != db.FindingDuplicate || f.StatusNote != "scanner noise" {
		t.Fatalf("finding after bulk: %+v err=%v", f, err)
	}

	// Same status and a new reason is still an update the caller should hear about.
	body = `{"ids":[` + strconv.FormatInt(fid, 10) + `],"status":"duplicate","status_note":"reworded"}`
	w = httptest.NewRecorder()
	s.bulkPatchFindingStatus(w, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"updated":1`) {
		t.Fatalf("reason-only bulk update not counted: %d %s", w.Code, w.Body)
	}
}
