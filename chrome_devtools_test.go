package main

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDevtoolsToolMeta(t *testing.T) {
	cases := []struct {
		name, input, want string
	}{
		{"mcp__chrome-devtools__click", `{"pageId":1,"uid":"1_4"}`, "Clicked"},
		{"mcp__chrome-devtools__click", `{"uid":"1_4","dblClick":true}`, "Double-clicked"},
		{"mcp__chrome-devtools__fill", `{"uid":"1_2","value":"Buyer"}`, "Set a field to “Buyer”"},
		{"mcp__chrome-devtools__fill_form", `{"elements":[{"uid":"a","value":"1"},{"uid":"b","value":"2"}]}`, "Filled 2 fields"},
		{"mcp__chrome-devtools__type_text", `{"text":"hello"}`, "Typed “hello”"},
		{"mcp__chrome-devtools__press_key", `{"key":"Enter"}`, "Pressed Enter"},
		{"mcp__chrome-devtools__navigate_page", `{"type":"url","url":"https://example.com/"}`, "Opened https://example.com/"},
		{"mcp__chrome-devtools__navigate_page", `{"type":"back"}`, "Went back"},
		{"mcp__chrome-devtools__navigate_page", `{"type":"reload"}`, "Reloaded the page"},
		{"mcp__chrome-devtools__new_page", `{"url":"https://example.com/"}`, "Opened https://example.com/ in a new tab"},
		{"mcp__chrome-devtools__take_screenshot", `{}`, "Took a screenshot"},
		{"mcp__chrome-devtools__take_snapshot", `{}`, "Read the page"},
		{"mcp__chrome-devtools__evaluate_script", `{"function":"() => 1"}`, "Ran a script"},
		{"mcp__chrome-devtools__wait_for", `{"text":"Saved"}`, "Waited for “Saved”"},
		{"mcp__chrome-devtools__handle_dialog", `{"action":"dismiss"}`, "Dismissed a dialog"},
		{"mcp__chrome-devtools__list_pages", `{}`, ""},
		{"mcp__chrome-devtools__performance_start_trace", `{}`, "performance start trace"},
	}
	for _, c := range cases {
		if got := toolMeta(c.name, json.RawMessage(c.input)).Say; got != c.want {
			t.Errorf("%s %s: got %q, want %q", c.name, c.input, got, c.want)
		}
	}
	if short, ok := chromeTool("mcp__chrome-devtools__click"); !ok || short != "click" {
		t.Fatalf("chromeTool: %q %v", short, ok)
	}
	if got := activityLabel("mcp__chrome-devtools__navigate_page"); got != "in Chrome: navigate page" {
		t.Fatalf("label %q", got)
	}
	if got := toolSummary("mcp__chrome-devtools__navigate_page", json.RawMessage(`{"type":"url","url":"https://example.com/"}`)); got != "in Chrome: navigate page · https://example.com/" {
		t.Fatalf("summary %q", got)
	}
}

func chromeRunArgs(t *testing.T, key, devtools string) (string, error) {
	t.Helper()
	argsFile := filepath.Join(t.TempDir(), "args")
	fakeClaude(t, `head -n 1 >/dev/null
printf '%s\n' "$@" > "`+argsFile+`"
echo '{"type":"result","session_id":"x","result":"ok"}'
`)
	old := findDevtools
	findDevtools = func() string { return devtools }
	t.Cleanup(func() { findDevtools = old })
	a := newTestApp(t)
	if key != "" {
		if err := saveAPIKey(a.runner.dataDir, key); err != nil {
			t.Fatal(err)
		}
		if err := saveKeyMode(a.runner.dataDir, keyAlways); err != nil {
			t.Fatal(err)
		}
	}
	p, err := a.store.SaveProject(Project{Name: "Web", Chrome: true})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	if err := a.runner.Run(context.Background(), s, "hi", func(string, any) {}); err != nil {
		return "", err
	}
	raw, _ := os.ReadFile(argsFile)
	return string(raw), nil
}

func TestChromeRunWithAPIKeyUsesDevtools(t *testing.T) {
	got, err := chromeRunArgs(t, "sk-ant-api03-"+strings.Repeat("x", 40), "/opt/bin/chrome-devtools-mcp")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "--chrome\n") || strings.Contains(got, "mcp__claude-in-chrome") {
		t.Fatalf("API-key run still uses --chrome:\n%s", got)
	}
	if !strings.Contains(got, "mcp__chrome-devtools\n") {
		t.Fatalf("devtools tools not allowed:\n%s", got)
	}
	if !strings.Contains(got, `"chrome-devtools":{"args":["--autoConnect"],"command":"/opt/bin/chrome-devtools-mcp"`) {
		t.Fatalf("devtools server not in mcp config:\n%s", got)
	}
}

func TestChromeRunWithSubscriptionKeepsChromeFlag(t *testing.T) {
	got, err := chromeRunArgs(t, "", "/opt/bin/chrome-devtools-mcp")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "--chrome\n--allowedTools\nmcp__claude-in-chrome\n") {
		t.Fatalf("subscription run lost --chrome:\n%s", got)
	}
	if strings.Contains(got, "chrome-devtools") {
		t.Fatalf("subscription run started devtools:\n%s", got)
	}
}

func TestChromeRunWithAPIKeyNeedsDevtools(t *testing.T) {
	_, err := chromeRunArgs(t, "sk-ant-api03-"+strings.Repeat("x", 40), "")
	if err == nil || !strings.Contains(err.Error(), "npm i -g chrome-devtools-mcp") {
		t.Fatalf("want install hint, got %v", err)
	}
}
