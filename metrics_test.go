package main

import (
	"fmt"
	"testing"
	"time"
)

func setRun(t *testing.T, s *Store, id int64, startedAt time.Time) {
	t.Helper()
	if _, err := s.db.Exec(`UPDATE runs SET started_at=? WHERE id=?`, startedAt.UTC().Format(time.RFC3339), id); err != nil {
		t.Fatal(err)
	}
}

func finishedRun(t *testing.T, s *Store, sess Session, status string, cost float64, at time.Time) int64 {
	t.Helper()
	id, err := s.StartRun(sess)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.FinishRun(id, status, map[bool]string{true: "boom"}[status == RunError], RunUsage{CostUSD: cost, InputTokens: 100, OutputTokens: 10}); err != nil {
		t.Fatal(err)
	}
	setRun(t, s, id, at)
	return id
}

func TestDoneAtFollowsTheColumn(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "Shop")
	c := mustCard(t, s, p.ID, "login", "todo")
	doneAt := func() string {
		var v string
		_ = s.db.QueryRow(`SELECT done_at FROM cards WHERE id=?`, c.ID).Scan(&v)
		return v
	}
	if doneAt() != "" {
		t.Fatal("todo card has done_at")
	}
	s.MoveCard(c.ID, "done", 0)
	first := doneAt()
	if first == "" {
		t.Fatal("done card has no done_at")
	}
	s.MoveCard(c.ID, "done", 1)
	c, _ = s.Card(c.ID)
	c.Title = "login page"
	s.SaveCard(c)
	if doneAt() != first {
		t.Fatal("done_at changed while the card stayed done")
	}
	s.MoveCard(c.ID, "qa", 0)
	if doneAt() != "" {
		t.Fatal("done_at kept after leaving done")
	}
	born := mustCard(t, s, p.ID, "already done", "done")
	var v string
	_ = s.db.QueryRow(`SELECT done_at FROM cards WHERE id=?`, born.ID).Scan(&v)
	if v == "" {
		t.Fatal("card created in done has no done_at")
	}
}

func TestMetrics(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	shop := mustProject(t, a.store, "Shop")
	blog := mustProject(t, a.store, "Blog")
	qa, _ := a.store.CreateSession(shop.ID, "Login test", "qa", nil)
	pm, _ := a.store.CreateSession(blog.ID, "Plan", "pm", nil)
	now := time.Now()
	finishedRun(t, a.store, qa, RunOK, 0.5, now)
	finishedRun(t, a.store, qa, RunError, 0.25, now.AddDate(0, 0, -1))
	finishedRun(t, a.store, pm, RunOK, 1, now.AddDate(0, 0, -3))
	finishedRun(t, a.store, pm, RunOK, 9, now.AddDate(0, 0, -40))
	side, _ := a.store.StartSideRun(qa)
	_ = a.store.FinishRun(side, RunOK, "", RunUsage{CostUSD: 0.05})

	c := mustCard(t, a.store, shop.ID, "checkout", "todo")
	a.store.MoveCard(c.ID, "done", 0)
	a.store.db.Exec(`UPDATE cards SET created_at=? WHERE id=?`, now.Add(-4*time.Hour).UTC().Format(time.RFC3339), c.ID)
	mustCard(t, a.store, shop.ID, "search", "doing")
	mustCard(t, a.store, blog.ID, "post", "qa")

	var m Metrics
	do(t, h, "GET", "/api/metrics?days=7", nil).json(t, &m)
	if m.Runs != 3 || m.OK != 2 || m.Failed != 1 || m.Done != 1 || len(m.Daily) != 7 {
		t.Fatalf("counts: %+v", m)
	}
	if fmt.Sprintf("%.2f", m.CostUSD) != "1.80" || m.SuccessRate == nil || fmt.Sprintf("%.2f", *m.SuccessRate) != "0.67" {
		t.Fatalf("cost or rate: %v %v", m.CostUSD, m.SuccessRate)
	}
	if m.CycleP50Hours == nil || *m.CycleP50Hours < 3.9 || *m.CycleP50Hours > 4.1 {
		t.Fatalf("cycle: %v", m.CycleP50Hours)
	}
	if m.WIP["doing"] != 1 || m.WIP["qa"] != 1 || m.WIP["done"] != 0 {
		t.Fatalf("wip: %+v", m.WIP)
	}
	last := m.Daily[6]
	if last.Runs != 1 || last.Done != 1 || fmt.Sprintf("%.2f", last.CostUSD) != "0.55" || m.Daily[5].Failed != 1 {
		t.Fatalf("daily: %+v", m.Daily)
	}
	if len(m.ByProject) != 2 || m.ByProject[0].Name != "Shop" || m.ByProject[0].Done != 1 || m.ByAgent[0].Key != "qa" || m.ByAgent[0].Failed != 1 || last.Tokens == 0 {
		t.Fatalf("groups: %+v %+v", m.ByProject, m.ByAgent)
	}

	m = Metrics{}
	do(t, h, "GET", fmt.Sprintf("/api/metrics?days=90&project=%d", blog.ID), nil).json(t, &m)
	if m.Runs != 2 || m.CostUSD != 10 || m.Done != 0 || m.WIP["qa"] != 1 || m.WIP["doing"] != 0 {
		t.Fatalf("one project: %+v", m)
	}
	for _, q := range []string{"days=5", "days=x", "project=0", "project=abc"} {
		if r := do(t, h, "GET", "/api/metrics?"+q, nil); r.Code != 400 {
			t.Fatalf("%s: %d", q, r.Code)
		}
	}
	if r := do(t, h, "GET", "/api/metrics?project=999", nil); r.Code != 404 {
		t.Fatalf("missing project: %d", r.Code)
	}
}

func TestDigest(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	card := mustCard(t, a.store, p.ID, "checkout", "todo")
	s, _ := a.store.CreateSession(p.ID, "#1 checkout", "qa", &card.ID)
	other, _ := a.store.CreateSession(p.ID, "Explore", "lead", nil)
	now := time.Now()
	finishedRun(t, a.store, s, RunError, 0.1, now)
	finishedRun(t, a.store, s, RunOK, 0.2, now)
	finishedRun(t, a.store, other, RunError, 0.3, now)
	finishedRun(t, a.store, other, RunOK, 0.4, now.AddDate(0, 0, -1))
	a.store.MoveCard(card.ID, "done", 0)
	review := mustCard(t, a.store, p.ID, "search", "qa")

	var d Digest
	do(t, h, "GET", "/api/digest", nil).json(t, &d)
	if d.Day != now.Format(digestDay) || d.Next != "" || d.Prev != now.AddDate(0, 0, -1).Format(digestDay) {
		t.Fatalf("days: %+v", d)
	}
	if d.Runs != 3 || len(d.Chats) != 2 || fmt.Sprintf("%.2f", d.CostUSD) != "0.60" {
		t.Fatalf("totals: %+v", d)
	}
	if d.Chats[0].SessionID != other.ID || d.Chats[1].Runs != 2 || d.Chats[1].Status != RunOK {
		t.Fatalf("chats: %+v", d.Chats)
	}
	if len(d.Failed) != 1 || d.Failed[0].SessionID != other.ID || d.Failed[0].Error != "boom" {
		t.Fatalf("failed: %+v", d.Failed)
	}
	if len(d.Done) != 1 || d.Done[0].ID != card.ID || len(d.Waiting) != 1 || d.Waiting[0].ID != review.ID || len(d.Created) != 2 {
		t.Fatalf("cards: %+v %+v %+v", d.Done, d.Waiting, d.Created)
	}

	prev := d.Prev
	d = Digest{}
	do(t, h, "GET", "/api/digest?day="+prev, nil).json(t, &d)
	if d.Runs != 1 || len(d.Failed) != 0 || d.Next != now.Format(digestDay) || len(d.Done) != 0 {
		t.Fatalf("yesterday: %+v", d)
	}
	for _, q := range []string{"2026-13-01", "nope", now.AddDate(0, 0, 2).Format(digestDay)} {
		if r := do(t, h, "GET", "/api/digest?day="+q, nil); r.Code != 400 {
			t.Fatalf("%s: %d", q, r.Code)
		}
	}
}
