package main

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"
)

func TestRunFinishedSendsEventAndTracksUnseen(t *testing.T) {
	fakeClaude(t, resultWithCost)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	c := mustCard(t, a.store, p.ID, "Check login", "todo")
	cid := c.ID
	task, _ := a.store.CreateSession(p.ID, "#1 Check login", "qa", &cid)
	chat, _ := a.store.CreateSession(p.ID, "hi", "pm", nil)
	ch := a.events.Subscribe()
	defer a.events.Unsubscribe(ch)

	if err := a.runner.Run(context.Background(), task, "go", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	var got RunNotice
	select {
	case m := <-ch:
		if m.Event != "run" {
			t.Fatalf("event: %+v", m)
		}
		if err := json.Unmarshal([]byte(m.Data), &got); err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no run event")
	}
	if got.Status != RunOK || got.ProjectName != "Shop" || got.CardTitle != "Check login" || got.Agent != "qa" || got.CostUSD != 0.125 {
		t.Fatalf("notice: %+v", got)
	}

	if err := a.runner.Run(context.Background(), chat, "hi", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	h := a.routes()
	var unseen []RunNotice
	do(t, h, "GET", "/api/runs/unseen", nil).json(t, &unseen)
	if len(unseen) != 1 || unseen[0].ID != got.ID {
		t.Fatalf("unseen: %+v", unseen)
	}

	var res map[string]int64
	do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/seen", chat.ID), nil).json(t, &res)
	do(t, h, "POST", fmt.Sprintf("/api/cards/%d/seen", c.ID), nil).json(t, &res)
	if res["marked"] != 1 {
		t.Fatalf("marked: %+v", res)
	}
	do(t, h, "GET", "/api/runs/unseen", nil).json(t, &unseen)
	if len(unseen) != 0 {
		t.Fatalf("still unseen: %+v", unseen)
	}
}

func TestMarkSessionSeen(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	c := mustCard(t, s, p.ID, "T", "todo")
	cid := c.ID
	sess, _ := s.CreateSession(p.ID, "t", "qa", &cid)
	done, _ := s.StartRun(sess)
	_ = s.FinishRun(done, RunError, "boom", RunUsage{})
	if _, err := s.StartRun(sess); err != nil {
		t.Fatal(err)
	}
	if n, err := s.MarkRunsSeen("session", sess.ID); err != nil || n != 1 {
		t.Fatalf("marked %d %v", n, err)
	}
	if xs, _ := s.UnseenRuns(); len(xs) != 0 {
		t.Fatalf("unseen: %+v", xs)
	}
}
