package main

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestRunSplitsNotesFromAnswer(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Looking at the board."}}}'
echo '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__khinetic__board_list","input":{}}]}}'
echo '{"type":"stream_event","event":{"type":"content_block_start","content_block":{"type":"text"}}}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"All clear."}}}'
echo '{"type":"result","session_id":"x","result":"All clear."}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "New chat", "lead", nil)
	var notes []string
	if err := a.runner.Run(context.Background(), s, "status of https://www.example.com/a/b?x=1 please", func(ev string, d any) {
		if ev == "note" {
			notes = append(notes, d.(map[string]string)["text"])
		}
	}); err != nil {
		t.Fatal(err)
	}
	ms, _ := a.store.Messages(s.ID)
	roles := []string{}
	for _, m := range ms {
		roles = append(roles, m.Role+":"+m.Content)
	}
	want := "user:status of https://www.example.com/a/b?x=1 please|note:Looking at the board.|tool:board list|assistant:All clear."
	if strings.Join(roles, "|") != want || len(notes) != 1 {
		t.Fatalf("messages:\n%s\nnotes %q", strings.Join(roles, "|"), notes)
	}
	got, _ := a.store.Session(s.ID)
	if got.Title != "status of example.com link please" {
		t.Fatalf("title %q", got.Title)
	}
}

func TestProposalAndRename(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	q := mustProject(t, a.store, "Q")
	s, _ := a.store.CreateSession(p.ID, "study claude.ai link", "lead", nil)

	if _, isErr := call(t, h, p.ID, "board_propose", map[string]any{"cards": []any{map[string]any{"title": "x"}}}); !isErr {
		t.Fatal("propose without a session should fail")
	}
	rpcIn := func(pid int64, name string, args map[string]any) (string, bool) {
		r := do(t, h, "POST", fmt.Sprintf("/mcp/%d/%d", pid, s.ID), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": name, "arguments": args}})
		var out rpcResp
		r.json(t, &out)
		return out.Result.Content[0].Text, out.Result.IsError
	}
	if _, isErr := rpcIn(q.ID, "chat_rename", map[string]any{"title": "steal"}); !isErr {
		t.Fatal("rename from another project allowed")
	}
	text, isErr := rpcIn(p.ID, "board_propose", map[string]any{"note": "from planning", "cards": []any{
		map[string]any{"title": "Add trigger", "kind": "task", "priority": "high", "agent": "helper"},
		map[string]any{"title": "Bug: state list", "kind": "bug", "agent": "lead"},
		map[string]any{"title": "Retest", "kind": "weird"},
	}})
	if isErr || !strings.Contains(text, "3 proposed cards") {
		t.Fatalf("propose: %s", text)
	}
	if text, isErr := rpcIn(p.ID, "chat_rename", map[string]any{"title": "Checkout coupon notes"}); isErr {
		t.Fatalf("rename: %s", text)
	}
	if got, _ := a.store.Session(s.ID); got.Title != "Checkout coupon notes" {
		t.Fatalf("title %q", got.Title)
	}

	ms, _ := a.store.Messages(s.ID)
	if len(ms) != 1 || ms[0].Role != "proposal" {
		t.Fatalf("messages %+v", ms)
	}
	var prop Proposal
	json.Unmarshal([]byte(ms[0].Content), &prop)
	if prop.Cards[1].Agent != "" || prop.Cards[2].Kind != "task" || prop.Cards[2].Priority != "normal" {
		t.Fatalf("sanitised: %+v", prop)
	}
	url := fmt.Sprintf("/api/sessions/%d/proposals/%d", s.ID, ms[0].ID)
	r := do(t, h, "POST", url, map[string]any{"pick": []int{0, 2, 9}})
	if r.Code != 200 {
		t.Fatalf("accept: %d %s", r.Code, r.Body)
	}
	cards, _ := a.store.Cards(p.ID)
	if len(cards) != 2 || cards[0].Column != "todo" {
		t.Fatalf("cards %+v", cards)
	}
	do(t, h, "POST", url, map[string]any{"pick": []int{0, 1}})
	cards, _ = a.store.Cards(p.ID)
	if len(cards) != 3 {
		t.Fatalf("re-accept should only add the new one: %d", len(cards))
	}
	m, _ := a.store.Message(ms[0].ID)
	json.Unmarshal([]byte(m.Content), &prop)
	for i, c := range prop.Cards {
		if c.CardID == 0 {
			t.Fatalf("card %d not marked created", i)
		}
	}
	if r := do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/proposals/%d", s.ID+99, ms[0].ID), map[string]any{"pick": []int{0}}); r.Code != 404 {
		t.Fatalf("wrong session: %d", r.Code)
	}
}

func TestToolSummary(t *testing.T) {
	cases := map[string][2]string{
		"skill · docs":                         {"Skill", `{"skill":"docs"}`},
		"in Chrome: computer · screenshot":     {"mcp__claude-in-chrome__computer", `{"action":"screenshot"}`},
		"in Chrome: browser batch · 4 actions": {"mcp__claude-in-chrome__browser_batch", `{"actions":[1,2,3,4]}`},
		"guide · topic.index, topic.tabs":      {"mcp__claude_ai_Claude_Docs__guide", `{"items":["topic.index","topic.tabs"]}`},
		"in Chrome: navigate · https://docs.example.com/guide/getting-started/a/very/long/path/that/goes/well/past/ninety/characters?x=1": {"mcp__claude-in-chrome__navigate", `{"url":"https://docs.example.com/guide/getting-started/a/very/long/path/that/goes/well/past/ninety/characters?x=1","tabId":3}`},
		"in Chrome: browser batch · 2 actions · https://b.dev/2":                                                                          {"mcp__claude-in-chrome__browser_batch", `{"actions":[{"name":"navigate","input":{"url":"https://a.dev/1"}},{"name":"navigate","input":{"url":"https://b.dev/2"}}]}`},
		"in Chrome: navigate · javascript:alert(1)":                                                                                       {"mcp__claude-in-chrome__navigate", `{"url":"javascript:alert(1)"}`},
	}
	for want, in := range cases {
		if got := toolSummary(in[0], json.RawMessage(in[1])); got != want {
			t.Errorf("%s: got %q want %q", in[0], got, want)
		}
	}
}
