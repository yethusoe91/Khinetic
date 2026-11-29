package main

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
)

type rpcResp struct {
	ID     int `json:"id"`
	Result struct {
		ProtocolVersion string    `json:"protocolVersion"`
		Tools           []mcpTool `json:"tools"`
		IsError         bool      `json:"isError"`
		Content         []struct {
			Text string `json:"text"`
		} `json:"content"`
	} `json:"result"`
	Error *rpcErr `json:"error"`
}

func rpc(t *testing.T, h http.Handler, pid int64, method string, params any) rpcResp {
	t.Helper()
	r := do(t, h, "POST", fmt.Sprintf("/mcp/%d", pid), map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if r.Code != http.StatusOK {
		t.Fatalf("%s: status %d %s", method, r.Code, r.Body)
	}
	var out rpcResp
	r.json(t, &out)
	return out
}

func call(t *testing.T, h http.Handler, pid int64, name string, args map[string]any) (string, bool) {
	t.Helper()
	out := rpc(t, h, pid, "tools/call", map[string]any{"name": name, "arguments": args})
	if out.Error != nil {
		t.Fatalf("%s: rpc error %+v", name, out.Error)
	}
	if len(out.Result.Content) == 0 {
		t.Fatalf("%s: no content", name)
	}
	return out.Result.Content[0].Text, out.Result.IsError
}

func TestMCPInitializeAndList(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	hello := rpc(t, h, p.ID, "initialize", map[string]any{"protocolVersion": "2025-03-26"})
	if hello.Result.ProtocolVersion != "2025-03-26" {
		t.Fatalf("protocol echo: %+v", hello)
	}
	if def := rpc(t, h, p.ID, "initialize", map[string]any{}); def.Result.ProtocolVersion == "" {
		t.Fatal("no default protocol version")
	}
	list := rpc(t, h, p.ID, "tools/list", nil)
	names := map[string]bool{}
	for _, tool := range list.Result.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"board_list", "board_add", "board_update", "board_move", "remember", "recall", "forget", "task_run", "task_status"} {
		if !names[want] {
			t.Errorf("tools/list missing %s", want)
		}
	}
}

func TestMCPToolsCall(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	other := mustProject(t, a.store, "Other")

	text, isErr := call(t, h, p.ID, "board_add", map[string]any{"title": "Login bug", "kind": "bug", "priority": "high", "column": "qa"})
	if isErr || !strings.Contains(text, "to qa") {
		t.Fatalf("board_add: %q %v", text, isErr)
	}
	cs, _ := a.store.Cards(p.ID)
	if len(cs) != 1 || cs[0].Kind != "bug" || cs[0].Priority != "high" {
		t.Fatalf("card: %+v", cs)
	}
	id := cs[0].ID

	for _, args := range []map[string]any{
		{"title": ""},
		{"title": "x", "kind": "epic"},
		{"title": "x", "priority": "p0"},
		{"title": "x", "column": "later"},
	} {
		if text, isErr := call(t, h, p.ID, "board_add", args); !isErr {
			t.Errorf("board_add %v: want error, got %q", args, text)
		}
	}

	if text, isErr := call(t, h, p.ID, "board_move", map[string]any{"id": id, "column": "done"}); isErr || !strings.Contains(text, "done") {
		t.Fatalf("board_move: %q", text)
	}
	if c, _ := a.store.Card(id); c.Column != "done" {
		t.Fatalf("column: %s", c.Column)
	}
	if _, isErr := call(t, h, p.ID, "board_move", map[string]any{"id": id, "column": "nowhere"}); !isErr {
		t.Fatal("board_move bad column: want error")
	}
	if _, isErr := call(t, h, other.ID, "board_move", map[string]any{"id": id, "column": "todo"}); !isErr {
		t.Fatal("board_move from another project: want error")
	}
	if _, isErr := call(t, h, p.ID, "board_update", map[string]any{"id": fmt.Sprint(id), "title": "Renamed"}); isErr {
		t.Fatal("board_update with string id")
	}
	if c, _ := a.store.Card(id); c.Title != "Renamed" || c.Kind != "bug" {
		t.Fatalf("board_update: %+v", c)
	}

	if text, isErr := call(t, h, p.ID, "board_list", map[string]any{"column": "done"}); isErr || !strings.Contains(text, "Renamed") || strings.Contains(text, "## todo") {
		t.Fatalf("board_list: %q", text)
	}

	if text, isErr := call(t, h, p.ID, "remember", map[string]any{"content": "Staging is at stg.example", "tags": "env"}); isErr || !strings.Contains(text, "Saved memory") {
		t.Fatalf("remember: %q", text)
	}
	if _, isErr := call(t, h, p.ID, "remember", map[string]any{"content": "Global fact", "global": true}); isErr {
		t.Fatal("remember global")
	}
	if _, isErr := call(t, h, p.ID, "remember", map[string]any{}); !isErr {
		t.Fatal("remember empty: want error")
	}
	text, _ = call(t, h, p.ID, "recall", map[string]any{"query": "staging"})
	if !strings.Contains(text, "[project] Staging is at stg.example (tags: env)") {
		t.Fatalf("recall: %q", text)
	}
	text, _ = call(t, h, other.ID, "recall", map[string]any{})
	if strings.Contains(text, "Staging") || !strings.Contains(text, "[global] Global fact") {
		t.Fatalf("recall scope: %q", text)
	}
	if text, _ := call(t, h, p.ID, "recall", map[string]any{"query": "zzz"}); text != "No matching memories." {
		t.Fatalf("recall none: %q", text)
	}

	if text, isErr := call(t, h, p.ID, "nope", nil); !isErr || !strings.Contains(text, "unknown tool nope") {
		t.Fatalf("unknown tool: %q %v", text, isErr)
	}
	if text, _ := call(t, h, p.ID, "task_status", nil); text != "No tasks have been started yet." {
		t.Fatalf("task_status: %q", text)
	}
}

func TestMCPProtocolErrors(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	if out := rpc(t, h, p.ID, "bogus/method", nil); out.Error == nil || out.Error.Code != -32601 {
		t.Fatalf("unknown method: %+v", out)
	}
	r := do(t, h, "POST", fmt.Sprintf("/mcp/%d", p.ID), "{not json")
	if r.Code != http.StatusOK || !strings.Contains(string(r.Body), "-32700") {
		t.Fatalf("parse error: %d %s", r.Code, r.Body)
	}
	if r := do(t, h, "POST", fmt.Sprintf("/mcp/%d", p.ID), map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); r.Code != http.StatusAccepted {
		t.Fatalf("notification: %d", r.Code)
	}
	if r := do(t, h, "GET", fmt.Sprintf("/mcp/%d", p.ID), nil); r.Code != http.StatusMethodNotAllowed {
		t.Fatalf("GET: %d", r.Code)
	}
	if r := do(t, h, "POST", "/mcp/abc", map[string]any{"jsonrpc": "2.0", "id": 1, "method": "ping"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad project: %d", r.Code)
	}
	big := `{"jsonrpc":"2.0","id":1,"method":"ping","params":"` + strings.Repeat("x", maxBody) + `"}`
	if r := do(t, h, "POST", fmt.Sprintf("/mcp/%d", p.ID), big); !strings.Contains(string(r.Body), "-32700") {
		t.Fatalf("oversized body accepted: %d %.80s", r.Code, r.Body)
	}
}
