package main

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatMarkdownExport(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	s, err := a.store.CreateSession(p.ID, "Release / notes: v2?", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = a.store.AddMessage(s.ID, "user", "Write the notes")
	_, _ = a.store.AddMessage(s.ID, "tool", "ran a tool")
	_, _ = a.store.AddMessage(s.ID, "assistant", "Here they are.")
	r := httptest.NewRecorder()
	h.ServeHTTP(r, localRequest("GET", fmt.Sprintf("/api/sessions/%d/markdown", s.ID), nil))
	if r.Code != 200 {
		t.Fatalf("status %d", r.Code)
	}
	if cd := r.Result().Header.Get("Content-Disposition"); cd != `attachment; filename=Release-notes-v2.md` {
		t.Fatalf("disposition %q", cd)
	}
	want := "# Release / notes: v2?\n\n**You:**\n\nWrite the notes\n\n---\n\n**QA:**\n\nHere they are.\n"
	if got := r.Body.String(); got != want {
		t.Fatalf("markdown:\n%q\nwant\n%q", got, want)
	}
	if strings.Contains(r.Body.String(), "ran a tool") {
		t.Fatal("tool output leaked into the export")
	}
	if r := do(t, h, "GET", "/api/sessions/99999/markdown", nil); r.Code != 404 {
		t.Fatalf("missing chat: %d", r.Code)
	}
}
