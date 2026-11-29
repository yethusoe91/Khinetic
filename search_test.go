package main

import (
	"fmt"
	"net/url"
	"strings"
	"testing"
)

func TestSearchAcrossKinds(t *testing.T) {
	a := newTestApp(t)
	shop := mustProject(t, a.store, "Shop")
	other := mustProject(t, a.store, "Other")
	c, _ := a.store.SaveCard(Card{ProjectID: shop.ID, Title: "Checkout coupon", Body: "Apply 100% off code", Column: "todo"})
	mustCard(t, a.store, other.ID, "Checkout in other", "todo")
	s, _ := a.store.CreateSession(shop.ID, "Payments chat", "qa", nil)
	_, _ = a.store.AddMessage(s.ID, "assistant", strings.Repeat("filler ", 40)+"the coupon checkout fails on Safari "+strings.Repeat("tail ", 40))
	_, _ = a.store.AddMessage(s.ID, "tool", "coupon checkout tool line")
	if _, err := a.store.AddMemory(nil, "Staging checkout uses coupon TEST100", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.SaveArtifact(Artifact{ProjectID: shop.ID, Title: "Coupon test plan", Kind: "markdown", Content: "# Checkout\nCoupon cases"}); err != nil {
		t.Fatal(err)
	}

	h := a.routes()
	var r SearchResult
	do(t, h, "GET", "/api/search?q="+url.QueryEscape("coupon checkout"), nil).json(t, &r)
	if len(r.Cards) != 1 || r.Cards[0].ID != c.ID || r.Cards[0].Tag != "todo" || r.Cards[0].ProjectName != "Shop" {
		t.Fatalf("cards: %+v", r.Cards)
	}
	if len(r.Chats) != 1 || r.Chats[0].ID != s.ID || !strings.Contains(r.Chats[0].Snippet, "coupon checkout fails") ||
		!strings.HasPrefix(r.Chats[0].Snippet, "…") || !strings.HasSuffix(r.Chats[0].Snippet, "…") {
		t.Fatalf("chats: %+v", r.Chats)
	}
	if len(r.Memories) != 1 || r.Memories[0].ProjectID != nil || len(r.Artifacts) != 1 {
		t.Fatalf("memories %+v artifacts %+v", r.Memories, r.Artifacts)
	}

	do(t, h, "GET", "/api/search?q=checkout", nil).json(t, &r)
	if len(r.Cards) != 2 {
		t.Fatalf("all projects: %+v", r.Cards)
	}
	do(t, h, "GET", fmt.Sprintf("/api/search?q=checkout&project=%d", other.ID), nil).json(t, &r)
	if len(r.Cards) != 1 || r.Cards[0].ProjectName != "Other" || len(r.Chats) != 0 || len(r.Memories) != 1 {
		t.Fatalf("scoped: %+v", r)
	}

	do(t, h, "GET", "/api/search?q="+url.QueryEscape("100%"), nil).json(t, &r)
	if len(r.Cards) != 1 || len(r.Memories) != 0 {
		t.Fatalf("percent must be literal: cards %+v memories %+v", r.Cards, r.Memories)
	}
	do(t, h, "GET", "/api/search?q=+", nil).json(t, &r)
	if len(r.Cards)+len(r.Chats)+len(r.Memories)+len(r.Artifacts) != 0 {
		t.Fatalf("empty query: %+v", r)
	}
	if code := do(t, h, "GET", "/api/search?q="+strings.Repeat("x", 201), nil).Code; code != 400 {
		t.Fatalf("long query: %d", code)
	}
}

func TestSnippet(t *testing.T) {
	if got := snippet("short Text", []string{"text"}, 140); got != "short Text" {
		t.Fatalf("got %q", got)
	}
	if got := snippet("ñ"+strings.Repeat("a", 300)+"needle", []string{"NEEDLE"}, 30); !strings.Contains(got, "needle") || !strings.HasPrefix(got, "…") {
		t.Fatalf("got %q", got)
	}
}
