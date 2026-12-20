package main

import (
	"context"
	"encoding/json"
	"fmt"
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

// stubPortFile points the DevToolsActivePort check at a temp path: "ok" is a
// readable file, "missing" is no file, "denied" is a file that can't be read.
func stubPortFile(t *testing.T, state string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "DevToolsActivePort")
	switch state {
	case "ok":
		os.WriteFile(path, []byte("9222\n/devtools/browser/x\n"), 0o600)
	case "denied":
		os.WriteFile(path, []byte("9222\n"), 0o000)
		if _, err := os.ReadFile(path); err == nil {
			t.Skip("running as a user that can read mode 000 files")
		}
	}
	old := devtoolsPortFile
	devtoolsPortFile = func() string { return path }
	t.Cleanup(func() { devtoolsPortFile = old })
}

func chromeRunArgs(t *testing.T, key, devtools string) (string, error) {
	got, _, err := chromeRunMode(t, key, devtools, "")
	return got, err
}

// chromeRunMode runs one message in a Chrome project with the given Chrome
// mode and returns claude's args and the chat's system messages.
func chromeRunMode(t *testing.T, key, devtools, mode string) (string, []string, error) {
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
	p, err := a.store.SaveProject(Project{Name: "Web", Chrome: true, ChromeMode: mode})
	if err != nil {
		t.Fatal(err)
	}
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	var events []string
	if err := a.runner.Run(context.Background(), s, "hi", func(ev string, d any) {
		if ev == "system" {
			events = append(events, fmt.Sprint(d))
		}
	}); err != nil {
		return "", nil, err
	}
	raw, _ := os.ReadFile(argsFile)
	return string(raw), systemMessages(t, a, s.ID, events), nil
}

// systemMessages returns the chat's saved system messages, checking each was
// also sent live.
func systemMessages(t *testing.T, a *App, sid int64, events []string) []string {
	t.Helper()
	ms, _ := a.store.Messages(sid)
	var out []string
	for _, m := range ms {
		if m.Role == "system" {
			out = append(out, m.Content)
		}
	}
	if len(out) != len(events) {
		t.Fatalf("saved notes %q, sent %q", out, events)
	}
	return out
}

const devtoolsBin = "/opt/bin/chrome-devtools-mcp"

func TestChromeRunWithAPIKeyUsesDevtools(t *testing.T) {
	got, err := chromeRunArgs(t, testKey, devtoolsBin)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "--chrome\n") || strings.Contains(got, "mcp__claude-in-chrome") {
		t.Fatalf("API-key run still uses --chrome:\n%s", got)
	}
	if !strings.Contains(got, "mcp__chrome-devtools\n") {
		t.Fatalf("devtools tools not allowed:\n%s", got)
	}
	// Default is a separate test browser: no --autoConnect.
	if !strings.Contains(got, `"chrome-devtools":{"args":[],"command":"/opt/bin/chrome-devtools-mcp"`) {
		t.Fatalf("devtools server not in mcp config:\n%s", got)
	}
}

func TestChromeModeMineAutoConnects(t *testing.T) {
	stubPortFile(t, "ok")
	got, notes, err := chromeRunMode(t, testKey, devtoolsBin, chromeMine)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, `"chrome-devtools":{"args":["--autoConnect"],"command":"/opt/bin/chrome-devtools-mcp"`) {
		t.Fatalf("use my Chrome did not auto-connect:\n%s", got)
	}
	if len(notes) != 0 {
		t.Fatalf("unexpected notes %q", notes)
	}
}

func TestChromeModeSeparateIgnoresPortFile(t *testing.T) {
	stubPortFile(t, "ok")
	got, notes, err := chromeRunMode(t, testKey, devtoolsBin, "")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "--autoConnect") || len(notes) != 0 {
		t.Fatalf("separate browser auto-connected or noted %q:\n%s", notes, got)
	}
}

func TestChromeModeMineFallsBack(t *testing.T) {
	for _, state := range []string{"missing", "denied"} {
		t.Run(state, func(t *testing.T) {
			stubPortFile(t, state)
			got, notes, err := chromeRunMode(t, testKey, devtoolsBin, chromeMine)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(got, "--autoConnect") || !strings.Contains(got, `"chrome-devtools":{"args":[]`) {
				t.Fatalf("no fallback to a separate browser:\n%s", got)
			}
			if len(notes) != 1 || notes[0] != chromeFallbackNote {
				t.Fatalf("notes %q", notes)
			}
			for _, w := range []string{"Full Disk Access", "Privacy & Security", "chrome://inspect/#remote-debugging"} {
				if !strings.Contains(notes[0], w) {
					t.Fatalf("note lacks %q: %s", w, notes[0])
				}
			}
		})
	}
}

func TestChromeModeIgnoredOnSubscription(t *testing.T) {
	stubPortFile(t, "missing")
	got, notes, err := chromeRunMode(t, "", devtoolsBin, chromeMine)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "--chrome\n") || strings.Contains(got, "chrome-devtools") || len(notes) != 0 {
		t.Fatalf("subscription run changed by Chrome mode, notes %q:\n%s", notes, got)
	}
}

// The limit retry on the key uses the project's Chrome choice too.
func TestLimitRetryUsesChromeMode(t *testing.T) {
	for _, state := range []string{"ok", "missing"} {
		t.Run(state, func(t *testing.T) {
			stubPortFile(t, state)
			argsFile := filepath.Join(t.TempDir(), "args")
			fakeClaude(t, `head -n 1 >/dev/null
if [ -n "$ANTHROPIC_API_KEY" ]; then
  printf '%s\n' "$@" > "`+argsFile+`"
  echo '{"type":"result","session_id":"k1","result":"done on key"}'
else
  echo '{"type":"result","session_id":"s1","is_error":true,"result":"You'"'"'ve hit your limit"}'
  exit 1
fi
`)
			old := findDevtools
			findDevtools = func() string { return devtoolsBin }
			t.Cleanup(func() { findDevtools = old })
			a := newTestApp(t)
			if err := saveAPIKey(a.runner.dataDir, testKey); err != nil {
				t.Fatal(err)
			}
			p, _ := a.store.SaveProject(Project{Name: "Web", Chrome: true, ChromeMode: chromeMine})
			s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
			var events []string
			if err := a.runner.Run(context.Background(), s, "hi", func(ev string, d any) {
				if ev == "system" {
					events = append(events, fmt.Sprint(d))
				}
			}); err != nil {
				t.Fatal(err)
			}
			got, _ := os.ReadFile(argsFile)
			notes := systemMessages(t, a, s.ID, events)
			if state == "ok" {
				if !strings.Contains(string(got), `"args":["--autoConnect"]`) || len(notes) != 1 || notes[0] != limitNote {
					t.Fatalf("retry did not use my Chrome, notes %q:\n%s", notes, got)
				}
				return
			}
			if strings.Contains(string(got), "--autoConnect") || !strings.Contains(string(got), `"chrome-devtools":{"args":[]`) {
				t.Fatalf("retry did not fall back:\n%s", got)
			}
			if strings.Join(notes, "|") != limitNote+"|"+chromeFallbackNote {
				t.Fatalf("notes %q", notes)
			}
		})
	}
}

func TestProjectChromeModeSaved(t *testing.T) {
	a := newTestApp(t)
	p, err := a.store.SaveProject(Project{Name: "Web", Chrome: true, ChromeMode: chromeMine})
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := a.store.Project(p.ID); got.ChromeMode != chromeMine {
		t.Fatalf("chrome_mode %q", got.ChromeMode)
	}
}
func TestChromeRunWithSubscriptionKeepsChromeFlag(t *testing.T) {
	got, err := chromeRunArgs(t, "", devtoolsBin)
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
	_, err := chromeRunArgs(t, testKey, "")
	if err == nil || !strings.Contains(err.Error(), "npm i -g chrome-devtools-mcp") {
		t.Fatalf("want install hint, got %v", err)
	}
}
