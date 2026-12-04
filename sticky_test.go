package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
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

func TestAgentAddsNotes(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	text, isErr := call(t, h, p.ID, "notes_add", map[string]any{"items": []any{"Call the vendor", "Pack\nlaptop"}})
	if isErr || !strings.Contains(text, "Added 2") {
		t.Fatalf("add: %s", text)
	}
	xs, _ := a.store.Sticky()
	if len(xs) != 2 || xs[0].Text != "Call the vendor" || xs[1].Text != "Pack\nlaptop" {
		t.Fatalf("stored %+v", xs)
	}
	a.store.UpdateSticky(xs[0].ID, nil, &[]bool{true}[0])
	if text, _ := call(t, h, p.ID, "notes_list", nil); !strings.Contains(text, "- [x] Call the vendor") || !strings.Contains(text, "- [ ] Pack") {
		t.Fatalf("list: %s", text)
	}
	if _, isErr := call(t, h, p.ID, "notes_add", map[string]any{"items": []any{"  "}}); !isErr {
		t.Fatal("blank item accepted")
	}
	if xs, _ := a.store.Sticky(); len(xs) != 2 {
		t.Fatalf("partial add on error: %d", len(xs))
	}
}
