package main

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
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
	case <-time.After(20 * time.Second):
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
	if len(unseen) != 2 || unseen[1].ID != got.ID || unseen[0].SessionID == nil || *unseen[0].SessionID != chat.ID {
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

func TestDesktopNoticeOnlyWithoutOpenTab(t *testing.T) {
	fakeClaude(t, resultWithCost)
	a := newTestApp(t)
	got := make(chan [2]string, 4)
	a.desktop = func(title, body string) { got <- [2]string{title, body} }
	p := mustProject(t, a.store, "Shop")
	c := mustCard(t, a.store, p.ID, "Check login", "todo")
	cid := c.ID
	task, _ := a.store.CreateSession(p.ID, "#1 Check login", "qa", &cid)
	chat, _ := a.store.CreateSession(p.ID, "Plan release", "pm", nil)

	run := func(s Session) [2]string {
		t.Helper()
		if err := a.runner.Run(context.Background(), s, "go", func(string, any) {}); err != nil {
			t.Fatal(err)
		}
		select {
		case n := <-got:
			return n
		case <-time.After(20 * time.Second):
			t.Fatal("no desktop notice")
		}
		return [2]string{}
	}
	if n := run(task); n[0] != fmt.Sprintf("QA finished #%d Check login", c.ID) || n[1] != "Shop" {
		t.Fatalf("card notice: %v", n)
	}
	if n := run(chat); n[0] != "PM replied in Plan release" {
		t.Fatalf("chat notice: %v", n)
	}

	tab := a.events.Subscribe()
	defer a.events.Unsubscribe(tab)
	go func() {
		for range tab {
		}
	}()
	if err := a.runner.Run(context.Background(), chat, "again", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	select {
	case n := <-got:
		t.Fatalf("desktop notice while a tab is open: %v", n)
	case <-time.After(300 * time.Millisecond):
	}
}

func TestRunNoticeTextForFailures(t *testing.T) {
	long := strings.Repeat("x", 500)
	title, body := RunNotice{AgentRun: AgentRun{Agent: "lead", Status: RunError, Error: long}, ProjectName: "Shop", SessionTitle: "Plan"}.text()
	if title != "Lead failed on Plan" || !strings.HasPrefix(body, "Shop · xxx") || len([]rune(body)) > 220 {
		t.Fatalf("%q %q", title, body)
	}
}

func TestOldChatRunsMarkedSeenOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p := mustProject(t, s, "Shop")
	chat, _ := s.CreateSession(p.ID, "hi", "pm", nil)
	id, _ := s.StartRun(chat)
	_ = s.FinishRun(id, RunOK, "", RunUsage{})
	unseen := func(s *Store) int {
		xs, err := s.UnseenRuns()
		if err != nil {
			t.Fatal(err)
		}
		return len(xs)
	}
	if n := unseen(s); n != 1 {
		t.Fatalf("new chat reply unseen = %d", n)
	}
	s.db.Close()
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	if n := unseen(s); n != 1 {
		t.Fatalf("restart cleared unseen chat reply: %d", n)
	}
	_, _ = s.db.Exec(`DELETE FROM counters WHERE name='chat_unseen'`)
	s.db.Close()
	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if n := unseen(s); n != 0 {
		t.Fatalf("upgrade kept old chat runs unseen: %d", n)
	}
}
