package main

import (
	"testing"
)

func TestStatusStates(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	get := func() appStatus {
		t.Helper()
		var st appStatus
		do(t, h, "GET", "/api/status", nil).json(t, &st)
		return st
	}
	if st := get(); st.State != StatusIdle || len(st.Working) != 0 || st.Notes == nil {
		t.Fatalf("empty: %+v", st)
	}
	p := mustProject(t, a.store, "Shop")
	chat, _ := a.store.CreateSession(p.ID, "plan", "pm", nil)
	run, err := a.store.StartRun(chat)
	if err != nil {
		t.Fatal(err)
	}
	a.store.FinishRun(run, RunOK, "", RunUsage{})
	run2, _ := a.store.StartRun(chat)
	a.store.FinishRun(run2, RunOK, "", RunUsage{})
	st := get()
	if st.State != StatusDone || len(st.Finished) != 1 || st.Finished[0].Title != "plan" || st.Finished[0].Project != "Shop" {
		t.Fatalf("done: %+v", st)
	}
	card := mustCard(t, a.store, p.ID, "check the site", "qa")
	st = get()
	if st.State != StatusWaiting || len(st.Review) != 1 || st.Review[0].CardID != card.ID {
		t.Fatalf("waiting: %+v", st)
	}
	a.store.MarkRunsSeen("session", chat.ID)
	a.store.MoveCard(card.ID, "done", 0)
	a.store.AddSticky("buy milk", "")
	if st := get(); st.State != StatusIdle || len(st.Notes) != 1 {
		t.Fatalf("idle again: %+v", st)
	}
}
