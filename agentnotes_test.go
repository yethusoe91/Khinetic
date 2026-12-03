package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestAgentNotesInPrompt(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "x", "qa", nil)
	base := a.runner.systemPrompt(p, s)
	if strings.Contains(base, "standing instructions") {
		t.Fatal("notes section shown with no notes")
	}
	if r := do(t, h, "PUT", "/api/agents/qa/notes", map[string]any{"body": "Write test cases as a table."}); r.Code != 204 {
		t.Fatalf("save global: %d %s", r.Code, r.Body)
	}
	if r := do(t, h, "PUT", "/api/agents/qa/notes", map[string]any{"project_id": p.ID, "body": "Use the checkout story template."}); r.Code != 204 {
		t.Fatalf("save project: %d %s", r.Code, r.Body)
	}
	if r := do(t, h, "PUT", "/api/agents/nobody/notes", map[string]any{"body": "x"}); r.Code != 400 {
		t.Fatalf("unknown agent: %d", r.Code)
	}
	if r := do(t, h, "PUT", "/api/agents/qa/notes", map[string]any{"project_id": 999, "body": "x"}); r.Code != 404 {
		t.Fatalf("unknown project: %d", r.Code)
	}
	if r := do(t, h, "PUT", "/api/agents/qa/notes", map[string]any{"body": strings.Repeat("a", maxAgentNote+1)}); r.Code != 400 {
		t.Fatalf("too long: %d", r.Code)
	}
	prompt := a.runner.systemPrompt(p, s)
	if !strings.HasPrefix(prompt, persona("qa").Prompt) || !strings.HasSuffix(prompt, "Write test cases as a table.\n\nFor this project:\nUse the checkout story template.") {
		t.Fatalf("prompt: %s", prompt)
	}
	other := mustProject(t, a.store, "Other")
	if strings.Contains(a.runner.systemPrompt(other, s), "checkout story") {
		t.Fatal("project note leaked into another project")
	}

	var list []agentView
	do(t, h, "GET", fmt.Sprintf("/api/agents?project=%d", p.ID), nil).json(t, &list)
	if len(list) != len(Personas) || list[2].Key != "qa" || list[2].Project != "Use the checkout story template." || list[2].Prompt != prompt {
		t.Fatalf("list: %+v", list[2])
	}
	do(t, h, "GET", "/api/agents", nil).json(t, &list)
	if list[2].Project != "" || list[2].Global != "Write test cases as a table." {
		t.Fatalf("global list: %+v", list[2])
	}

	do(t, h, "PUT", "/api/agents/qa/notes", map[string]any{"body": "  "})
	if a.store.AgentNote(0, "qa") != "" {
		t.Fatal("empty body should clear")
	}
	if err := a.store.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if a.store.AgentNote(p.ID, "qa") != "" {
		t.Fatal("project notes kept after delete")
	}
}

func TestRoleProposeFlow(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "x", "pm", nil)
	rpc := func(args map[string]any) (string, bool) {
		r := do(t, h, "POST", fmt.Sprintf("/mcp/%d/%d", p.ID, s.ID), map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call", "params": map[string]any{"name": "role_propose", "arguments": args}})
		var out rpcResp
		r.json(t, &out)
		return out.Result.Content[0].Text, out.Result.IsError
	}
	if _, isErr := call(t, h, p.ID, "role_propose", map[string]any{"text": "x"}); !isErr {
		t.Fatal("propose without a session should fail")
	}
	if _, isErr := rpc(map[string]any{"text": " "}); !isErr {
		t.Fatal("empty text accepted")
	}
	if text, isErr := rpc(map[string]any{"text": "Link the Jira epic in every story.", "why": "user asked twice", "scope": "weird"}); isErr {
		t.Fatalf("propose: %s", text)
	}
	rpc(map[string]any{"text": "Always use emoji.", "scope": "all"})
	ms, _ := a.store.Messages(s.ID)
	if len(ms) != 2 || ms[0].Role != "role_note" {
		t.Fatalf("messages: %+v", ms)
	}
	var n RoleNote
	json.Unmarshal([]byte(ms[0].Content), &n)
	if n.Agent != "pm" || n.Scope != "project" || n.Why != "user asked twice" {
		t.Fatalf("note: %+v", n)
	}
	url := fmt.Sprintf("/api/sessions/%d/role-notes/%d", s.ID, ms[0].ID)
	if r := do(t, h, "POST", url, map[string]any{"action": "maybe"}); r.Code != 400 {
		t.Fatalf("bad action: %d", r.Code)
	}
	a.store.SetAgentNote(p.ID, "pm", "Keep stories short.")
	if r := do(t, h, "POST", url, map[string]any{"action": "add", "text": "Link the Jira epic in every story and bug."}); r.Code != 200 {
		t.Fatalf("add: %d %s", r.Code, r.Body)
	}
	if got := a.store.AgentNote(p.ID, "pm"); got != "Keep stories short.\nLink the Jira epic in every story and bug." {
		t.Fatalf("note body: %q", got)
	}
	if r := do(t, h, "POST", url, map[string]any{"action": "add"}); r.Code != 400 {
		t.Fatalf("second answer: %d", r.Code)
	}
	url2 := fmt.Sprintf("/api/sessions/%d/role-notes/%d", s.ID, ms[1].ID)
	if r := do(t, h, "POST", url2, map[string]any{"action": "dismiss"}); r.Code != 200 {
		t.Fatalf("dismiss: %d", r.Code)
	}
	if a.store.AgentNote(0, "pm") != "" {
		t.Fatal("dismiss saved a note")
	}
	m, _ := a.store.Message(ms[1].ID)
	if !strings.Contains(m.Content, `"status":"dismissed"`) {
		t.Fatalf("status: %s", m.Content)
	}
	other, _ := a.store.CreateSession(p.ID, "y", "pm", nil)
	if r := do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/role-notes/%d", other.ID, ms[1].ID), map[string]any{"action": "add"}); r.Code != 404 {
		t.Fatalf("cross-chat answer: %d", r.Code)
	}
}
