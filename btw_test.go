package main

import (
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
