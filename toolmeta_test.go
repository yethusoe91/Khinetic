package main

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestToolMetaSay(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"mcp__claude-in-chrome__computer", `{"action":"left_click","ref":"ref_1","action_summary":"Opens the Filters menu"}`, "Opens the Filters menu"},
		{"mcp__claude-in-chrome__computer", `{"action":"left_click","coordinate":[1,2]}`, "Clicked"},
		{"mcp__claude-in-chrome__computer", `{"action":"type","text":"ccd_existing_new_buyer"}`, "Typed “ccd_existing_new_buyer”"},
		{"mcp__claude-in-chrome__computer", `{"action":"wait","duration":3}`, "Waited 3s"},
		{"mcp__claude-in-chrome__find", `{"query":"Add button"}`, "Looked for “Add button”"},
		{"mcp__claude-in-chrome__form_input", `{"ref":"ref_2","value":"Buyer"}`, "Set a field to “Buyer”"},
		{"mcp__claude-in-chrome__javascript_tool", `{"action":"javascript_exec","text":"1"}`, "Ran a script"},
		{"mcp__claude-in-chrome__tabs_context_mcp", `{}`, ""},
		{"Bash", `{"command":"ls"}`, ""},
	}
	for _, c := range cases {
		if got := toolMeta(c.name, json.RawMessage(c.input)).Say; got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.name, c.input, got, c.want)
		}
	}
}

func TestToolMetaBatchSteps(t *testing.T) {
	in := `{"actions":[{"name":"computer","input":{"action":"left_click","action_summary":"Opens the runbook"}},{"name":"computer","input":{"action":"wait","duration":2}},{"name":"tabs_context_mcp","input":{}},{"name":"get_page_text","input":{}}]}`
	got := toolMeta("mcp__claude-in-chrome__browser_batch", json.RawMessage(in)).Steps
	want := []string{"Opens the runbook", "Waited 2s", "", "Read the page"}
	if len(got) != len(want) {
		t.Fatalf("steps %q", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("steps %q", got)
		}
	}
}

func TestRunStoresToolResults(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"system","session_id":"fake-r"}'
echo '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t1","name":"mcp__claude-in-chrome__computer","input":{"action":"left_click","action_summary":"Opens the Add dialog"}}]}}'
echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t1","content":[{"type":"text","text":"Clicked"},{"type":"image","source":{"type":"base64","media_type":"image/png","data":"iVBORw0KGgo="}}]}]}}'
echo '{"type":"assistant","message":{"content":[{"type":"tool_use","id":"t2","name":"mcp__claude-in-chrome__find","input":{"query":"Save button"}}]}}'
echo '{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"t2","is_error":true,"content":"No tab with id 5"}]}}'
echo '{"type":"result","session_id":"fake-r","result":"Done"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	done := 0
	if err := a.runner.Run(context.Background(), s, "go", func(ev string, data any) {
		if ev == "tool_done" {
			done++
		}
	}); err != nil {
		t.Fatal(err)
	}
	if done != 2 {
		t.Fatalf("tool_done events: %d", done)
	}
	ms, _ := a.store.Messages(s.ID)
	var tools []Message
	for _, m := range ms {
		if m.Role == "tool" {
			tools = append(tools, m)
		}
	}
	if len(tools) != 2 {
		t.Fatalf("tool messages: %+v", ms)
	}
	var click, find ToolMeta
	_ = json.Unmarshal(tools[0].Meta, &click)
	_ = json.Unmarshal(tools[1].Meta, &find)
	if click.Say != "Opens the Add dialog" || click.State != "ok" {
		t.Fatalf("click meta %+v", click)
	}
	if find.State != "err" || find.Err != "No tab with id 5" {
		t.Fatalf("find meta %+v", find)
	}
	if len(tools[0].Attachments) != 1 || tools[0].Attachments[0].Mime != "image/png" || len(tools[1].Attachments) != 0 {
		t.Fatalf("screenshots %+v / %+v", tools[0].Attachments, tools[1].Attachments)
	}
	b, err := os.ReadFile(tools[0].Attachments[0].Path)
	if err != nil || len(b) != 8 {
		t.Fatalf("screenshot file %v %d", err, len(b))
	}
}

func TestJudgeBatchStopAndNoMatch(t *testing.T) {
	meta := ToolMeta{Steps: []string{"Clicked", "Waited 2s", "Took a screenshot", "Looked for “Buy now”"}, State: "ok"}
	text := "[computer:left_click] Clicked on element ref_7\n[computer:wait] Waited for 2 seconds\n[browser_batch] Stopped before actions[2] (computer:screenshot): its tab is on, or is loading, a different site. actions[2] and the 1 after it were not run.\n\n\nTab Context:\n- Available tabs:\n  • tabId 41: \"Example Domains\" (\"https://www.iana.org/help/example-domains\")\n"
	judge(&meta, "browser_batch", text)
	if got := strings.Join(meta.StepStates, ","); got != "ok,ok,skip,skip" {
		t.Fatalf("states %s", got)
	}
	if meta.State != "warn" || meta.Err != "Stopped early: its tab is on, or is loading, a different site." {
		t.Fatalf("meta %+v", meta)
	}
	if u := tabURL(text); u != "https://www.iana.org/help/example-domains" {
		t.Fatalf("url %q", u)
	}
	one := ToolMeta{Say: "Looked for “Buy now”", State: "ok"}
	judge(&one, "find", "0 elements share words with the query, then other controls:\nref_2 link \"Home\"")
	if one.State != "warn" {
		t.Fatalf("find meta %+v", one)
	}
	ran := "Navigated\n\nTab Context:\n- Executed on tabId: 2\n- Available tabs:\n  • tabId 1: \"A\" (\"https://a.example/\")\n  • tabId 2: \"B\" (\"https://b.example/x\")\n"
	if u := tabURL(ran); u != "https://b.example/x" {
		t.Fatalf("executed tab url %q", u)
	}
}
