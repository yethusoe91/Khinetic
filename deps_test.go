package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSetDepsRules(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "Shop")
	other := mustProject(t, s, "Blog")
	a := mustCard(t, s, p.ID, "design", "todo")
	b := mustCard(t, s, p.ID, "build", "todo")
	c := mustCard(t, s, p.ID, "test", "todo")
	far := mustCard(t, s, other.ID, "elsewhere", "todo")

	if err := s.SetDeps(b, []int64{a.ID, a.ID}); err != nil {
		t.Fatal(err)
	}
	if err := s.SetDeps(c, []int64{b.ID}); err != nil {
		t.Fatal(err)
	}
	for name, deps := range map[string][]int64{"self": {a.ID}, "loop": {c.ID}, "other project": {far.ID}, "missing": {999}} {
		if err := s.SetDeps(a, deps); err == nil || !isInvalid(err) {
			t.Fatalf("%s: %v", name, err)
		}
	}
	got, _ := s.Card(b.ID)
	if len(got.WaitsFor) != 1 || got.WaitsFor[0] != a.ID || !got.Blocked {
		t.Fatalf("b: %+v", got)
	}
	s.MoveCard(a.ID, "done", 0)
	cs, _ := s.Cards(p.ID)
	for _, x := range cs {
		if x.ID == b.ID && (x.Blocked || len(x.WaitsFor) != 1) {
			t.Fatalf("b after a done: %+v", x)
		}
		if x.ID == c.ID && !x.Blocked {
			t.Fatal("c should still wait for b")
		}
	}
	many := make([]int64, maxDeps+1)
	for i := range many {
		many[i] = mustCard(t, s, p.ID, fmt.Sprint(i), "todo").ID
	}
	if err := s.SetDeps(c, many); err == nil {
		t.Fatal("too many deps allowed")
	}
	s.DeleteCard(a.ID)
	got, _ = s.Card(b.ID)
	if len(got.WaitsFor) != 0 || got.Blocked {
		t.Fatalf("deleted dep kept: %+v", got)
	}
	if _, err := s.SaveCard(Card{ProjectID: p.ID, Title: "bad agent", RunAgent: "lead"}); err == nil {
		t.Fatal("lead accepted as run agent")
	}
}

func isInvalid(err error) bool {
	return errors.Is(err, ErrInvalid)
}

func TestCardStartsWhenItsCardsAreDone(t *testing.T) {
	prompts := t.TempDir()
	fakeClaude(t, `head -n 1 > "`+prompts+`/$$"
echo '{"type":"result","session_id":"x","result":"ok"}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	design := mustCard(t, a.store, p.ID, "design", "todo")
	api := mustCard(t, a.store, p.ID, "api", "todo")
	var tests Card
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "test checkout", "run_agent": "qa", "waits_for": []int64{design.ID, api.ID}}).json(t, &tests)
	manual := mustCard(t, a.store, p.ID, "manual follow-up", "todo")
	a.store.SetDeps(manual, []int64{design.ID})

	if !tests.Blocked || tests.RunAgent != "qa" || len(tests.WaitsFor) != 2 {
		t.Fatalf("created: %+v", tests)
	}
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/move", design.ID), map[string]any{"column": "done"})
	if got, _ := a.store.Card(tests.ID); got.Column != "todo" || !got.Blocked {
		t.Fatalf("started too early: %+v", got)
	}
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/move", api.ID), map[string]any{"column": "done"})
	waitFor(t, "qa started the card", func() bool {
		cs, _ := a.cardsWithRuns(p.ID)
		for _, c := range cs {
			if c.ID == tests.ID {
				return c.SessionID != nil && c.Agent == "qa"
			}
		}
		return false
	})
	waitFor(t, "run finished", func() bool { return len(a.runner.Active()) == 0 })
	if got, _ := a.store.Card(manual.ID); got.Column != "todo" {
		t.Fatalf("card without agent started: %+v", got)
	}
	files, _ := os.ReadDir(prompts)
	if len(files) != 1 {
		t.Fatalf("runs: %d", len(files))
	}
	raw, _ := os.ReadFile(filepath.Join(prompts, files[0].Name()))
	if !strings.Contains(promptOf(t, raw), "test checkout") {
		t.Fatalf("prompt: %s", raw)
	}

	var edited Card
	do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", tests.ID), map[string]any{"title": "test checkout v2", "kind": "task", "priority": "normal"}).json(t, &edited)
	if edited.RunAgent != "qa" || len(edited.WaitsFor) != 2 {
		t.Fatalf("edit without those fields dropped them: %+v", edited)
	}
	do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", tests.ID), map[string]any{"title": "t", "kind": "task", "priority": "normal", "run_agent": "", "waits_for": []int64{}}).json(t, &edited)
	if edited.RunAgent != "" || len(edited.WaitsFor) != 0 {
		t.Fatalf("clear: %+v", edited)
	}
	if r := do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", design.ID), map[string]any{"title": "d", "kind": "task", "priority": "normal", "waits_for": []int64{tests.ID, design.ID}}); r.Code != 400 {
		t.Fatalf("self dep: %d %s", r.Code, r.Body)
	}
}

func TestReadyCardWaitsForAFreeAgent(t *testing.T) {
	gate := filepath.Join(t.TempDir(), "gate")
	fakeClaude(t, `head -n 1 >/dev/null
i=0
while [ ! -f "`+gate+`" ] && [ $i -lt 400 ]; do sleep 0.05; i=$((i+1)); done
echo '{"type":"result","session_id":"x","result":"ok"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	for i := range maxRuns {
		c := mustCard(t, a.store, p.ID, fmt.Sprint("busy ", i), "todo")
		if _, err := a.startTask(c, "helper"); err != nil {
			t.Fatal(err)
		}
	}
	first := mustCard(t, a.store, p.ID, "first", "doing")
	next, _ := a.store.SaveCard(Card{ProjectID: p.ID, Title: "next", RunAgent: "pm", WaitsFor: []int64{first.ID}})
	a.store.MoveCard(first.ID, "done", 0)
	var pending int
	a.store.db.QueryRow(`SELECT auto_pending FROM cards WHERE id=?`, next.ID).Scan(&pending)
	if pending != 1 {
		t.Fatal("ready card not kept for later while all agents were busy")
	}
	os.WriteFile(gate, nil, 0o644)
	waitFor(t, "next started after a run ended", func() bool {
		var n int
		a.store.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE card_id=? AND agent='pm'`, next.ID).Scan(&n)
		return n == 1
	})
	waitFor(t, "pending flag cleared", func() bool {
		a.store.db.QueryRow(`SELECT auto_pending FROM cards WHERE id=?`, next.ID).Scan(&pending)
		return pending == 0
	})
	var n int
	a.store.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE card_id=?`, next.ID).Scan(&n)
	if n != 1 {
		t.Fatalf("card started %d times", n)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(a.runner.Active()) > 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
}

func TestLeadPlansAChain(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "plan", "lead", nil)
	tool := func(name string, args map[string]any) (string, bool) {
		var out rpcResp
		do(t, h, "POST", fmt.Sprintf("/mcp/%d/%d", p.ID, s.ID), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}).json(t, &out)
		return out.Result.Content[0].Text, out.Result.IsError
	}
	if text, isErr := tool("board_propose", map[string]any{"cards": []any{
		map[string]any{"title": "a", "after": []int{1}},
	}}); !isErr || !strings.Contains(text, "come before it") {
		t.Fatalf("self after: %s", text)
	}
	if text, isErr := tool("board_propose", map[string]any{"cards": []any{
		map[string]any{"title": "Write stories", "agent": "pm"},
		map[string]any{"title": "Test plan", "agent": "qa", "after": []int{1}},
		map[string]any{"title": "Run tests", "agent": "qa", "after": []int{1, 2}},
	}}); isErr {
		t.Fatal(text)
	}
	ms, _ := a.store.Messages(s.ID)
	url := fmt.Sprintf("/api/sessions/%d/proposals/%d", s.ID, ms[len(ms)-1].ID)
	var res struct{ Created []Card }
	do(t, h, "POST", url, map[string]any{"pick": []int{2, 0}}).json(t, &res)
	if len(res.Created) != 2 || res.Created[0].Title != "Write stories" || res.Created[1].RunAgent != "qa" || len(res.Created[1].WaitsFor) != 1 || res.Created[1].WaitsFor[0] != res.Created[0].ID {
		t.Fatalf("first pick: %+v", res.Created)
	}
	do(t, h, "POST", url, map[string]any{"pick": []int{1}}).json(t, &res)
	plan := res.Created[0]
	if len(plan.WaitsFor) != 1 || plan.RunAgent != "qa" {
		t.Fatalf("later pick: %+v", plan)
	}

	text, _ := tool("board_add", map[string]any{"title": "Release", "waits_for": []any{float64(plan.ID)}, "agent": "pm"})
	if !strings.Contains(text, fmt.Sprintf("waits for #%d", plan.ID)) {
		t.Fatalf("add: %s", text)
	}
	text, _ = tool("board_list", map[string]any{})
	if !strings.Contains(text, fmt.Sprintf("Release waits for #%d, then pm starts it", plan.ID)) {
		t.Fatalf("list: %s", text)
	}
	if text, isErr := tool("task_run", map[string]any{"id": plan.ID, "agent": "qa"}); !isErr || !strings.Contains(text, "not done yet") {
		t.Fatalf("run blocked card: %s", text)
	}
	text, _ = tool("board_update", map[string]any{"id": plan.ID, "waits_for": []any{}})
	if c, _ := a.store.Card(plan.ID); len(c.WaitsFor) != 0 || c.RunAgent != "qa" {
		t.Fatalf("update cleared wrong fields: %s %+v", text, c)
	}
	if _, isErr := tool("board_update", map[string]any{"id": res.Created[0].ID, "waits_for": []any{float64(res.Created[0].ID)}}); !isErr {
		t.Fatal("self wait allowed through MCP")
	}
}

func TestReadyOnSaveOrDelete(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","session_id":"x","result":"ok"}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	done := mustCard(t, a.store, p.ID, "stories", "done")
	started := func(id int64) func() bool {
		return func() bool {
			var n int
			a.store.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE card_id=?`, id).Scan(&n)
			return n == 1
		}
	}
	var already Card
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "test", "run_agent": "qa", "waits_for": []int64{done.ID}}).json(t, &already)
	waitFor(t, "card with finished deps starts on create", started(already.ID))

	open := mustCard(t, a.store, p.ID, "design", "doing")
	waiting, _ := a.store.SaveCard(Card{ProjectID: p.ID, Title: "build", RunAgent: "helper", WaitsFor: []int64{done.ID, open.ID}})
	time.Sleep(100 * time.Millisecond)
	if started(waiting.ID)() {
		t.Fatal("started while #design is open")
	}
	do(t, h, "DELETE", fmt.Sprintf("/api/cards/%d", open.ID), nil)
	waitFor(t, "deleting the open dep starts it", started(waiting.ID))
	waitFor(t, "runs end", func() bool { return len(a.runner.Active()) == 0 })
}

func TestDigestCountsPastTheList(t *testing.T) {
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	for i := range 55 {
		mustCard(t, a.store, p.ID, fmt.Sprint("review ", i), "qa")
	}
	d, err := a.store.Digest(time.Now(), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Waiting) != 50 || d.WaitingN != 55 || d.CreatedN != 55 {
		t.Fatalf("waiting %d/%d created %d", len(d.Waiting), d.WaitingN, d.CreatedN)
	}
}
