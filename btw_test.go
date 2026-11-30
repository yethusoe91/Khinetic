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

func TestBtwForksWithoutTools(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fakeClaude(t, `printf '%s\n' "$@" > "`+argsFile+`"
q=$(cat)
echo '{"type":"result","is_error":false,"result":"It is filling the billing form.","total_cost_usd":0.01,"usage":{"input_tokens":3,"output_tokens":2}}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	_ = a.store.UpdateSession(s.ID, "", "claude-main")
	run, _ := a.store.StartRun(s)
	_ = a.store.FinishRun(run, RunOK, "", RunUsage{})

	var res btwResult
	r := do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/btw", s.ID), map[string]string{"text": "which form are you on?"})
	if r.Code != 200 {
		t.Fatalf("btw: %d %s", r.Code, r.Body)
	}
	r.json(t, &res)
	if res.A != "It is filling the billing form." || res.Q != "which form are you on?" {
		t.Fatalf("res %+v", res)
	}
	args, _ := os.ReadFile(argsFile)
	for _, want := range []string{"--resume\nclaude-main\n--fork-session", "--tools\n\n", "--no-session-persistence", "--strict-mcp-config"} {
		if !strings.Contains(string(args), want) {
			t.Fatalf("missing %q in args:\n%s", want, args)
		}
	}
	ms, _ := a.store.Messages(s.ID)
	var got btwResult
	if len(ms) != 1 || ms[0].Role != "btw" || json.Unmarshal([]byte(ms[0].Content), &got) != nil || got.A != res.A {
		t.Fatalf("messages %+v", ms)
	}
	if st := a.store.LastRunStatus(s.ID); st != RunOK {
		t.Fatalf("side run changed last status: %s", st)
	}
	if u, _ := a.store.SessionUsage(s.ID); u.CostUSD < 0.01 {
		t.Fatalf("side cost not counted: %+v", u)
	}
	if fresh, _ := a.store.Session(s.ID); fresh.ClaudeID != "claude-main" {
		t.Fatal("btw changed the chat's claude session")
	}
}

func TestMidRunMessageIsRoutedByTheAgent(t *testing.T) {
	dir := t.TempDir()
	ready, second := filepath.Join(dir, "ready"), filepath.Join(dir, "second")
	fakeClaude(t, `case "$*" in
*--fork-session*)
  q=$(cat)
  case "$q" in
    *"form are you on"*) printf '%s\n' '{"type":"result","is_error":false,"result":"ASK\nOn the signup form."}' ;;
    *) echo '{"type":"result","is_error":false,"result":"STEER"}' ;;
  esac
  exit 0 ;;
esac
IFS= read -r first
`+replay("first")+`
echo '{"type":"system","subtype":"init","session_id":"s1"}'
touch "`+ready+`"
if IFS= read -r -t 5 line; then
  printf '%s\n' "$line" > "`+second+`"
  `+replay("line")+`
fi
echo '{"type":"result","session_id":"s1","result":"done"}'
IFS= read -r -t 3 rest || true
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	done := make(chan error, 1)
	go func() { done <- a.runner.Run(context.Background(), s, "Fill the form", func(string, any) {}) }()
	waitFile(t, ready)
	waitFor(t, "claude id saved", func() bool { x, _ := a.store.Session(s.ID); return x.ClaudeID == "s1" })

	var out struct {
		Status string
		Btw    btwResult
	}
	do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/inject", s.ID), map[string]any{"text": "which form are you on?", "auto": true}).json(t, &out)
	if out.Status != "answered" || out.Btw.A != "On the signup form." {
		t.Fatalf("question: %+v", out)
	}
	if len(a.runner.Pending(s.ID)) != 0 {
		t.Fatal("question was sent into the run")
	}
	do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/inject", s.ID), map[string]any{"text": "use the billing form instead", "auto": true}).json(t, &out)
	if out.Status != "sent" {
		t.Fatalf("instruction: %+v", out)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := promptOf(t, []byte(strings.TrimSpace(readFile(t, second)))); got != "use the billing form instead" {
		t.Fatalf("agent got %q", got)
	}
}

func TestRoutedAnswer(t *testing.T) {
	for in, want := range map[string]string{
		"ASK\nOn step 2.":           "On step 2.",
		"**ASK**\nOn step 2.":       "On step 2.",
		"ask: On step 2.":           "On step 2.",
		"STEER":                     "",
		"Understood, I'll skip it.": "",
		"ASK":                       "",
		"":                          "",
	} {
		if got, ok := routedAnswer(in); got != want || ok != (want != "") {
			t.Errorf("%q -> %q %v", in, got, ok)
		}
	}
}
