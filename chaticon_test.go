package main

import (
	"fmt"
	"net/http"
	"testing"
)

func TestChatIcon(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "plan", "pm", nil)
	path := fmt.Sprintf("/api/sessions/%d", s.ID)
	if r := do(t, h, "PATCH", path, map[string]string{"icon": "🌵"}); r.Code != http.StatusOK {
		t.Fatalf("set icon: %d %s", r.Code, r.Body)
	}
	got, _ := a.store.Session(s.ID)
	if got.Icon != "🌵" {
		t.Fatalf("icon %q", got.Icon)
	}
	for _, bad := range []string{"abc", "<b>", "🌵 🌵", "🌵🌵🌵🌵🌵🌵🌵🌵🌵", "🌵\u202e", "\u200b🌵"} {
		if r := do(t, h, "PATCH", path, map[string]string{"icon": bad}); r.Code != http.StatusBadRequest {
			t.Fatalf("icon %q accepted: %d", bad, r.Code)
		}
	}
	do(t, h, "PATCH", path, map[string]string{"icon": ""})
	if got, _ = a.store.Session(s.ID); got.Icon != "" {
		t.Fatalf("reset icon %q", got.Icon)
	}
	if r := do(t, h, "PATCH", "/api/sessions/999", map[string]string{"icon": "🌵"}); r.Code != http.StatusNotFound {
		t.Fatalf("missing chat: %d", r.Code)
	}
}

func TestChatIconKeepsJoinedEmoji(t *testing.T) {
	for _, ok := range []string{"👩\u200d💻", "🛠️"} {
		if _, valid := chatIconValue(ok); !valid {
			t.Errorf("%q rejected", ok)
		}
	}
}
