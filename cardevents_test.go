package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCardTimeline(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	var dep, c Card
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "Base"}).json(t, &dep)
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "Login"}).json(t, &c)
	do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", c.ID), map[string]any{"title": "Login bug", "body": "steps", "kind": "bug", "priority": "high", "waits_for": []int64{dep.ID}})
	do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", c.ID), map[string]any{"title": "Login bug", "body": "steps", "kind": "bug", "priority": "high", "waits_for": []int64{dep.ID}})
	s, err := a.store.CreateSession(p.ID, "t", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.callTool(p.ID, s.ID, "board_move", map[string]any{"id": float64(c.ID), "column": "qa"}); err != nil {
		t.Fatal(err)
	}
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/review", c.ID), map[string]any{"action": "back", "note": "also check lockout"})
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/move", c.ID), map[string]any{"column": "qa", "position": 0})
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/review", c.ID), map[string]any{"action": "approve"})

	var got struct {
		Card   Card
		Events []CardEvent
	}
	do(t, h, "GET", fmt.Sprintf("/api/cards/%d/activity", c.ID), nil).json(t, &got)
	var seen []string
	for _, e := range got.Events {
		seen = append(seen, e.Actor+":"+e.Kind+":"+e.Detail)
	}
	want := []string{
		"you:created:",
		"you:edited:title, details, kind",
		"you:priority:normal>high",
		fmt.Sprintf("you:waits:#%d", dep.ID),
		"qa:moved:todo>qa",
		"you:sent_back:also check lockout",
		"you:moved:todo>qa",
		"you:approved:",
	}
	if strings.Join(seen, "\n") != strings.Join(want, "\n") {
		t.Fatalf("events:\n%s\nwant:\n%s", strings.Join(seen, "\n"), strings.Join(want, "\n"))
	}
	if got.Card.Column != "done" {
		t.Fatalf("card: %+v", got.Card)
	}

	out, err := a.callTool(p.ID, s.ID, "board_list", map[string]any{"id": float64(c.ID)})
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"History (oldest first):", "qa moved it todo → qa", "you sent it back: also check lockout", "you approved it"} {
		if !strings.Contains(out, w) {
			t.Fatalf("board_list misses %q:\n%s", w, out)
		}
	}
	if out, _ := a.callTool(p.ID, s.ID, "board_list", nil); strings.Contains(out, "History") {
		t.Fatalf("full board shows history:\n%s", out)
	}
	if r := do(t, h, "GET", "/api/cards/999/activity", nil); r.Code != 404 {
		t.Fatalf("missing card: %d", r.Code)
	}
}
