package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestReviewCard(t *testing.T) {
	promptFile := filepath.Join(t.TempDir(), "prompt")
	fakeClaude(t, `head -n 1 > "`+promptFile+`"
echo '{"type":"result","session_id":"x","result":"fixed"}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	url := func(id int64) string { return fmt.Sprintf("/api/cards/%d/review", id) }

	plain := mustCard(t, a.store, p.ID, "no run yet", "qa")
	a.store.MoveCard(plain.ID, "qa", 0)
	if r := do(t, h, "POST", url(plain.ID), map[string]string{"action": "back"}); r.Code != http.StatusBadRequest {
		t.Fatalf("back without note: %d", r.Code)
	}
	r := do(t, h, "POST", url(plain.ID), map[string]string{"action": "back", "note": "TC-02 missing"})
	var res ReviewResult
	r.json(t, &res)
	if res.Card.Column != "todo" || !strings.Contains(res.Card.Body, "**Review note:** TC-02 missing") || res.SessionID != nil {
		t.Fatalf("back without run: %+v", res)
	}

	ran := mustCard(t, a.store, p.ID, "login test", "qa")
	s, _ := a.store.CreateSession(p.ID, "#2", "qa", &ran.ID)
	a.store.MoveCard(ran.ID, "qa", 0)
	r = do(t, h, "POST", url(ran.ID), map[string]string{"action": "back", "note": "also check lockout"})
	r.json(t, &res)
	if res.Card.Column != "doing" || res.SessionID == nil || *res.SessionID != s.ID {
		t.Fatalf("back with run: %d %s", r.Code, r.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for a.runner.Running(s.ID) && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	raw, _ := os.ReadFile(promptFile)
	got := promptOf(t, raw)
	if !strings.Contains(got, "also check lockout") || !strings.Contains(got, `"qa" again`) {
		t.Fatalf("prompt: %s", got)
	}

	a.runner.mu.Lock()
	a.runner.runs[s.ID] = &RunState{SessionID: s.ID, ProjectID: p.ID, StartedAt: time.Now(), cancel: func() {}}
	a.runner.mu.Unlock()
	if r := do(t, h, "POST", url(ran.ID), map[string]string{"action": "back", "note": "x"}); r.Code != http.StatusConflict {
		t.Fatalf("busy: %d", r.Code)
	}
	a.runner.mu.Lock()
	delete(a.runner.runs, s.ID)
	a.runner.mu.Unlock()

	r = do(t, h, "POST", url(ran.ID), map[string]string{"action": "approve"})
	r.json(t, &res)
	if res.Card.Column != "done" {
		t.Fatalf("approve: %+v", res)
	}
	if r := do(t, h, "POST", url(ran.ID), map[string]string{"action": "nope"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad action: %d", r.Code)
	}
	if r := do(t, h, "POST", url(999), map[string]string{"action": "approve"}); r.Code != http.StatusNotFound {
		t.Fatalf("missing: %d", r.Code)
	}
}
