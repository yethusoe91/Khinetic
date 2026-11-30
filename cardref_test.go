package main

import (
	"fmt"
	"strings"
	"testing"
)

func TestCardMentionsReachTheAgent(t *testing.T) {
	a := newTestApp(t)
	shop := mustProject(t, a.store, "Shop")
	blog := mustProject(t, a.store, "Blog")
	login, err := a.store.SaveCard(Card{ProjectID: shop.ID, Title: "Login regression", Body: "Users get logged out after 5 minutes.", Column: "todo", Kind: "bug", Priority: "high"})
	if err != nil {
		t.Fatal(err)
	}
	other, err := a.store.SaveCard(Card{ProjectID: blog.ID, Title: "Blog secret", Column: "todo", Kind: "task", Priority: "normal"})
	if err != nil {
		t.Fatal(err)
	}
	s, err := a.store.CreateSession(shop.ID, "t", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	text := fmt.Sprintf("Retest #%d and #%d, not #%d or #999 or abc#%d", login.ID, login.ID, other.ID, login.ID)
	in, err := a.buildInput(s, text, nil)
	if err != nil {
		t.Fatal(err)
	}
	if in.Shown != text {
		t.Fatalf("shown text changed: %q", in.Shown)
	}
	if !strings.Contains(in.Prompt, "Cards mentioned in this message:") || !strings.Contains(in.Prompt, "Login regression (todo, bug, high priority)\nUsers get logged out") {
		t.Fatalf("card context missing: %q", in.Prompt)
	}
	if strings.Count(in.Prompt, "Login regression") != 1 || strings.Contains(in.Prompt, "Blog secret") {
		t.Fatalf("wrong cards: %q", in.Prompt)
	}
	flood := strings.Repeat("#999 ", 50) + fmt.Sprintf("#%d", login.ID)
	if in, _ := a.buildInput(s, flood, nil); strings.Contains(in.Prompt, "Cards mentioned") {
		t.Fatalf("refs past the check limit were looked up")
	}
	plain, _ := a.buildInput(s, "no cards here", nil)
	if plain.Prompt != "no cards here" {
		t.Fatalf("plain: %q", plain.Prompt)
	}
}
