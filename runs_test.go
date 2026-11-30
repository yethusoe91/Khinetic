package main

import (
	"context"
	"fmt"
	"math"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const resultWithCost = `head -n 1 >/dev/null
echo '{"type":"system","session_id":"fake-r"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"done"}}}'
echo '{"type":"result","session_id":"fake-r","result":"done","total_cost_usd":0.125,"num_turns":3,"usage":{"input_tokens":10,"output_tokens":20,"cache_read_input_tokens":300,"cache_creation_input_tokens":40}}'
`

func TestRunRecordsUsage(t *testing.T) {
	fakeClaude(t, resultWithCost)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	c := mustCard(t, a.store, p.ID, "Check login", "todo")
	cid := c.ID
	s, _ := a.store.CreateSession(p.ID, "#1 Check login", "qa", &cid)
	for range 2 {
		if err := a.runner.Run(context.Background(), s, "go", func(string, any) {}); err != nil {
			t.Fatal(err)
		}
	}

	runs, err := a.store.CardRuns(c.ID)
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs: %+v %v", runs, err)
	}
	r := runs[0]
	if r.Status != RunOK || r.Agent != "qa" || r.EndedAt == "" || r.CostUSD != 0.125 || r.Turns != 3 ||
		r.InputTokens != 10 || r.OutputTokens != 20 || r.CacheRead != 300 || r.CacheWrite != 40 {
		t.Fatalf("run: %+v", r)
	}

	h := a.routes()
	var cr struct {
		Runs  []AgentRun `json:"runs"`
		Usage Usage      `json:"usage"`
	}
	do(t, h, "GET", fmt.Sprintf("/api/cards/%d/runs", c.ID), nil).json(t, &cr)
	if len(cr.Runs) != 2 || cr.Usage.Runs != 2 || cr.Usage.CostUSD != 0.25 || cr.Usage.CacheRead != 600 {
		t.Fatalf("card runs: %+v", cr)
	}

	var msgs struct {
		Usage Usage `json:"usage"`
	}
	do(t, h, "GET", fmt.Sprintf("/api/sessions/%d/messages", s.ID), nil).json(t, &msgs)
	if msgs.Usage.CostUSD != 0.25 {
		t.Fatalf("session usage: %+v", msgs.Usage)
	}

	var rep ProjectUsageReport
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/usage", p.ID), nil).json(t, &rep)
	if rep.Today.CostUSD != 0.25 || rep.Week.Runs != 2 || rep.Total.Runs != 2 {
		t.Fatalf("project usage: %+v", rep)
	}

	var rooms []struct {
		CostToday float64 `json:"cost_today"`
	}
	do(t, h, "GET", "/api/floor", nil).json(t, &rooms)
	if len(rooms) != 1 || rooms[0].CostToday != 0.25 {
		t.Fatalf("floor: %+v", rooms)
	}

	if code := do(t, h, "GET", "/api/cards/999/runs", nil).Code; code != 404 {
		t.Fatalf("missing card: %d", code)
	}
}

func TestRunRecordsFailure(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","is_error":true,"result":"rate limited","total_cost_usd":0.01}'
exit 1
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	c := mustCard(t, a.store, p.ID, "T", "todo")
	cid := c.ID
	s, _ := a.store.CreateSession(p.ID, "t", "helper", &cid)
	if err := a.runner.Run(context.Background(), s, "go", func(string, any) {}); err == nil || err.Error() != "rate limited" {
		t.Fatalf("err: %v", err)
	}
	runs, _ := a.store.CardRuns(c.ID)
	if len(runs) != 1 || runs[0].Status != RunError || runs[0].Error != "rate limited" || runs[0].CostUSD != 0.01 {
		t.Fatalf("runs: %+v", runs)
	}
	if st := a.store.LastRunStatus(s.ID); st != RunError {
		t.Fatalf("last status: %q", st)
	}
	out, err := a.callTool(p.ID, 0, "task_status", nil)
	if err != nil || !strings.Contains(out, "failed") {
		t.Fatalf("task_status: %q %v", out, err)
	}
}

func TestRunsSurviveDeletesAndRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	st, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p := mustProject(t, st, "P")
	c := mustCard(t, st, p.ID, "T", "todo")
	cid := c.ID
	s, _ := st.CreateSession(p.ID, "t", "pm", &cid)
	done, _ := st.StartRun(s)
	if err := st.FinishRun(done, RunOK, "", RunUsage{CostUSD: 1.5}); err != nil {
		t.Fatal(err)
	}
	if _, err := st.StartRun(s); err != nil {
		t.Fatal(err)
	}
	st.db.Close()

	st, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.db.Close()
	runs, _ := st.CardRuns(c.ID)
	if len(runs) != 2 || runs[0].Status != RunError || runs[0].EndedAt == "" || runs[1].Status != RunOK {
		t.Fatalf("after restart: %+v", runs)
	}

	if err := st.DeleteSession(s.ID); err != nil {
		t.Fatal(err)
	}
	if err := st.DeleteCard(c.ID); err != nil {
		t.Fatal(err)
	}
	u, _ := st.ProjectUsage(p.ID, time.Time{})
	if u.Runs != 2 || math.Abs(u.CostUSD-1.5) > 1e-9 {
		t.Fatalf("project usage after deletes: %+v", u)
	}
	if err := st.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if u, _ := st.ProjectUsage(p.ID, time.Time{}); u.Runs != 0 {
		t.Fatalf("runs kept after project delete: %+v", u)
	}
}

func TestStartOfDay(t *testing.T) {
	loc := time.FixedZone("ICT", 7*3600)
	got := startOfDay(time.Date(2026, 11, 30, 1, 30, 0, 0, loc))
	if !got.Equal(time.Date(2026, 11, 30, 0, 0, 0, 0, loc)) {
		t.Fatalf("got %v", got)
	}
}
