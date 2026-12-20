package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestStickyChecklist(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	var x StickyItem
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "  call   the vendor "}).json(t, &x)
	if x.Text != "call the vendor" || x.Done {
		t.Fatalf("added %+v", x)
	}
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "write notes"})
	if r := do(t, h, "POST", "/api/sticky", map[string]string{"text": "   "}); r.Code != http.StatusBadRequest {
		t.Fatalf("blank text: %d", r.Code)
	}
	var two StickyItem
	do(t, h, "POST", "/api/sticky", map[string]string{"text": " buy milk \r\n\n\n  and  bread "}).json(t, &two)
	if two.Text != "buy milk\nand bread" {
		t.Fatalf("two lines %q", two.Text)
	}
	do(t, h, "DELETE", fmt.Sprintf("/api/sticky/%d", two.ID), nil)
	if r := do(t, h, "POST", "/api/sticky", map[string]string{"text": strings.Repeat("a\n", 11)}); r.Code != http.StatusBadRequest {
		t.Fatalf("too many lines: %d", r.Code)
	}
	if r := do(t, h, "POST", "/api/sticky", map[string]string{"text": strings.Repeat("a", 501)}); r.Code != http.StatusBadRequest {
		t.Fatalf("long text: %d", r.Code)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]bool{"done": true}).json(t, &x)
	if !x.Done || x.Text != "call the vendor" {
		t.Fatalf("checked %+v", x)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]string{"text": "call Ana"}).json(t, &x)
	if !x.Done || x.Text != "call Ana" {
		t.Fatalf("renamed %+v", x)
	}
	if r := do(t, h, "PATCH", "/api/sticky/999", map[string]bool{"done": true}); r.Code != http.StatusNotFound {
		t.Fatalf("missing item: %d", r.Code)
	}
	do(t, h, "POST", "/api/sticky/clear", nil)
	var xs []StickyItem
	do(t, h, "GET", "/api/sticky", nil).json(t, &xs)
	if len(xs) != 1 || xs[0].Text != "write notes" {
		t.Fatalf("after clear %+v", xs)
	}
	do(t, h, "DELETE", fmt.Sprintf("/api/sticky/%d", xs[0].ID), nil)
	do(t, h, "GET", "/api/sticky", nil).json(t, &xs)
	if len(xs) != 0 {
		t.Fatalf("after delete %+v", xs)
	}
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "one"})
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "two"})
	do(t, h, "POST", "/api/sticky/clear", map[string]bool{"all": true})
	do(t, h, "GET", "/api/sticky", nil).json(t, &xs)
	if len(xs) != 0 {
		t.Fatalf("after clear all %+v", xs)
	}
}

func callIn(t *testing.T, h http.Handler, pid, sid int64, name string, args map[string]any) (string, bool) {
	t.Helper()
	var out rpcResp
	do(t, h, "POST", fmt.Sprintf("/mcp/%d/%d", pid, sid), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}}).json(t, &out)
	if len(out.Result.Content) == 0 {
		t.Fatalf("%s: no content", name)
	}
	return out.Result.Content[0].Text, out.Result.IsError
}

func TestAgentAddsNotes(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	chat, _ := a.store.CreateSession(p.ID, "plan", "pm", nil)
	text, isErr := callIn(t, h, p.ID, chat.ID, "notes_add", map[string]any{"items": []any{"Call the vendor", "Pack\nlaptop"}})
	if isErr || !strings.Contains(text, "Added 2") {
		t.Fatalf("add: %s", text)
	}
	xs, _ := a.store.Sticky()
	if len(xs) != 2 || xs[0].Text != "Call the vendor" || xs[1].Text != "Pack\nlaptop" {
		t.Fatalf("stored %+v", xs)
	}
	a.store.UpdateSticky(xs[0].ID, nil, &[]bool{true}[0], nil)
	if text, _ := callIn(t, h, p.ID, chat.ID, "notes_list", nil); !strings.Contains(text, "- [x] Call the vendor") || !strings.Contains(text, "- [ ] Pack") {
		t.Fatalf("list: %s", text)
	}
	if _, isErr := callIn(t, h, p.ID, chat.ID, "notes_add", map[string]any{"items": []any{"  "}}); !isErr {
		t.Fatal("blank item accepted")
	}
	far := time.Now().AddDate(2, 0, 0).Format(time.RFC3339)
	if _, isErr := callIn(t, h, p.ID, chat.ID, "notes_add", map[string]any{"items": []any{"later"}, "remind_at": far}); !isErr {
		t.Fatal("reminder two years out accepted")
	}
	card := mustCard(t, a.store, p.ID, "check the site", "doing")
	run, _ := a.store.CreateSession(p.ID, "run", "qa", &card.ID)
	for _, tool := range []string{"notes_add", "notes_list"} {
		if text, isErr := callIn(t, h, p.ID, run.ID, tool, map[string]any{"items": []any{"x"}}); !isErr {
			t.Fatalf("%s worked in a card run: %s", tool, text)
		}
	}
	if text, isErr := call(t, h, p.ID, "notes_list", nil); !isErr {
		t.Fatalf("notes_list worked without a chat: %s", text)
	}
	if xs, _ := a.store.Sticky(); len(xs) != 2 {
		t.Fatalf("notes changed by rejected calls: %d", len(xs))
	}
}

func TestStickyReminders(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	shown := make(chan string, 4)
	a.desktop = func(title, body string) { shown <- body }
	var x StickyItem
	if r := do(t, h, "POST", "/api/sticky", map[string]string{"text": "call", "remind_at": "tomorrow"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad time accepted: %d", r.Code)
	}
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "call the vendor", "remind_at": "2026-12-04T15:30:00+07:00"}).json(t, &x)
	if x.RemindAt != "2026-12-04T08:30:00Z" {
		t.Fatalf("stored %q", x.RemindAt)
	}
	var done StickyItem
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "already done", "remind_at": "2026-12-04T08:00:00Z"}).json(t, &done)
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", done.ID), map[string]bool{"done": true})
	a.sendReminders(time.Date(2026, 12, 4, 8, 29, 0, 0, time.UTC))
	if xs, _ := a.store.DueSticky(time.Date(2026, 12, 4, 8, 29, 0, 0, time.UTC)); len(xs) != 0 {
		t.Fatalf("early reminder: %+v", xs)
	}
	due, _ := a.store.DueSticky(time.Date(2026, 12, 4, 8, 31, 0, 0, time.UTC))
	if len(due) != 1 || due[0].ID != x.ID {
		t.Fatalf("due %+v", due)
	}
	if again, _ := a.store.DueSticky(time.Date(2026, 12, 4, 9, 0, 0, 0, time.UTC)); len(again) != 0 {
		t.Fatalf("reminded twice: %+v", again)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]string{"remind_at": "2026-12-05T01:00:00Z"}).json(t, &x)
	if x.Reminded || x.RemindAt != "2026-12-05T01:00:00Z" {
		t.Fatalf("snoozed %+v", x)
	}
	a.sendReminders(time.Date(2026, 12, 5, 1, 0, 0, 0, time.UTC))
	select {
	case body := <-shown:
		if body != "call the vendor" {
			t.Fatalf("shown %q", body)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("no reminder shown")
	}
	if len(shown) != 0 {
		t.Fatalf("extra reminders: %d", len(shown))
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]string{"remind_at": ""}).json(t, &x)
	if x.RemindAt != "" {
		t.Fatalf("cleared %+v", x)
	}
}

func TestStickyCanvas(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	var x StickyItem
	do(t, h, "POST", "/api/sticky", map[string]string{"text": "plain"}).json(t, &x)
	if x.X != -1 || x.Y != -1 || x.Color != "" {
		t.Fatalf("new note should be unplaced: %+v", x)
	}
	var placed StickyItem
	do(t, h, "POST", "/api/sticky", map[string]any{"text": "here", "x": 40, "y": 90, "color": "pink"}).json(t, &placed)
	if placed.X != 40 || placed.Y != 90 || placed.Color != "pink" {
		t.Fatalf("placed note: %+v", placed)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]any{"x": 300, "y": 99999, "color": "blue"}).json(t, &x)
	if x.X != 300 || x.Y != maxStickyPos || x.Color != "blue" || x.Text != "plain" {
		t.Fatalf("moved note: %+v", x)
	}
	if r := do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]string{"color": "red"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad color: %d", r.Code)
	}
	if r := do(t, h, "POST", "/api/sticky", map[string]string{"text": "x", "color": "red"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad color on add: %d", r.Code)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]int{"w": 5000, "h": 10}).json(t, &x)
	if x.W != maxStickyW || x.H != minStickyH || x.X != 300 {
		t.Fatalf("sized note: %+v", x)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]int{"w": 0, "h": 0}).json(t, &x)
	if x.W != 0 || x.H != 0 {
		t.Fatalf("size reset: %+v", x)
	}
	do(t, h, "PATCH", fmt.Sprintf("/api/sticky/%d", x.ID), map[string]int{"w": 400}).json(t, &x)
	do(t, h, "POST", "/api/sticky/tidy", nil)
	xs, err := a.store.Sticky()
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range xs {
		if n.X != -1 || n.Y != -1 {
			t.Fatalf("tidy left a position: %+v", n)
		}
		if n.ID == x.ID && (n.Color != "blue" || n.W != 400) {
			t.Fatalf("tidy should keep color: %+v", n)
		}
	}
}
