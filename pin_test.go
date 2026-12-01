package main

import (
	"fmt"
	"net/http"
	"testing"
)

func TestPinChat(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "Checkout v2", "qapm", nil)

	r := do(t, h, "PATCH", fmt.Sprintf("/api/sessions/%d", s.ID), map[string]any{"pinned": true})
	if r.Code != http.StatusOK {
		t.Fatalf("pin: %d %s", r.Code, r.Body)
	}
	var list []Session
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/sessions", p.ID), nil).json(t, &list)
	if len(list) != 1 || !list[0].Pinned || list[0].Title != "Checkout v2" {
		t.Fatalf("pinned chat: %+v", list)
	}

	do(t, h, "PATCH", fmt.Sprintf("/api/sessions/%d", s.ID), map[string]any{"pinned": false, "title": "Checkout v3"})
	got, _ := a.store.Session(s.ID)
	if got.Pinned || got.Title != "Checkout v3" {
		t.Fatalf("unpin and rename: %+v", got)
	}

	if r := do(t, h, "PATCH", fmt.Sprintf("/api/sessions/%d", s.ID), map[string]any{}); r.Code != http.StatusBadRequest {
		t.Fatalf("empty patch: %d", r.Code)
	}
	if r := do(t, h, "PATCH", "/api/sessions/999", map[string]any{"pinned": true}); r.Code != http.StatusNotFound {
		t.Fatalf("missing chat: %d", r.Code)
	}
}
