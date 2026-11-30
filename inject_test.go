package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const replay = `echo '{"type":"user", "isReplay": true, "message":{"role":"user","content":"x"}}'`

func steerableClaude(t *testing.T) (ready, second string) {
	dir := t.TempDir()
	ready, second = filepath.Join(dir, "ready"), filepath.Join(dir, "second")
	fakeClaude(t, `IFS= read -r first
`+replay+`
echo '{"type":"system","subtype":"init","session_id":"s1"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Filling the form. "}}}'
touch "`+ready+`"
if IFS= read -r -t 5 line; then
  printf '%s\n' "$line" > "`+second+`"
  `+replay+`
fi
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Used the billing form."}}}'
echo '{"type":"result","session_id":"s1","result":"Used the billing form.","total_cost_usd":0.2,"usage":{"input_tokens":10,"output_tokens":5}}'
IFS= read -r -t 3 rest || true
`)
	return ready, second
}

func waitFile(t *testing.T, path string) {
	t.Helper()
	waitFor(t, path, func() bool { _, err := os.Stat(path); return err == nil })
}

func TestMessageSentMidRunReachesTheAgent(t *testing.T) {
	ready, second := steerableClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	var events []string
	done := make(chan error, 1)
	go func() {
		done <- a.runner.Run(context.Background(), s, "Fill the signup form", func(ev string, d any) {
			if ev == "user" {
				events = append(events, fmt.Sprint(d.(map[string]any)["text"]))
			}
		})
	}()
	waitFile(t, ready)
	if err := a.runner.Inject(s.ID, RunInput{Shown: "Use the billing form instead", Prompt: "Use the billing form instead"}); err != nil {
		t.Fatal(err)
	}
	if got := a.runner.Pending(s.ID); len(got) != 1 {
		t.Fatalf("pending %v", got)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if got := promptOf(t, []byte(strings.TrimSpace(readFile(t, second)))); got != "Use the billing form instead" {
		t.Fatalf("agent got %q", got)
	}
	if len(events) != 1 || events[0] != "Use the billing form instead" {
		t.Fatalf("user events %v", events)
	}
	ms, _ := a.store.Messages(s.ID)
	var roles []string
	for _, m := range ms {
		roles = append(roles, m.Role+":"+m.Content)
	}
	want := "user:Fill the signup form|note:Filling the form.|user:Use the billing form instead|assistant:Used the billing form."
	if strings.Join(roles, "|") != want {
		t.Fatalf("messages:\n%s\nwant\n%s", strings.Join(roles, "|"), want)
	}
	if err := a.runner.Inject(s.ID, RunInput{Shown: "late", Prompt: "late"}); err != ErrNotRunning {
		t.Fatalf("inject after run: %v", err)
	}
}

func TestUnreadMidRunMessageRunsNext(t *testing.T) {
	dir := t.TempDir()
	ready, log := filepath.Join(dir, "ready"), filepath.Join(dir, "log")
	fakeClaude(t, `IFS= read -r first
printf '%s\n' "$first" >> "`+log+`"
`+replay+`
if [ ! -f "`+ready+`" ]; then
  touch "`+ready+`"
  sleep 0.5
fi
echo '{"type":"result","session_id":"s1","result":"ok"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	done := make(chan error, 1)
	go func() { done <- a.runner.Run(context.Background(), s, "first", func(string, any) {}) }()
	waitFile(t, ready)
	if err := a.runner.Inject(s.ID, RunInput{Shown: "second", Prompt: "second"}); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	waitFor(t, "queued message to run", func() bool {
		ms, _ := a.store.Messages(s.ID)
		return len(ms) >= 4 && ms[2].Role == "user" && ms[2].Content == "second" && !a.runner.Running(s.ID)
	})
	if q, _ := a.store.Queued(s.ID); len(q) != 0 {
		t.Fatalf("queue not drained: %v", q)
	}
}

func TestInjectWhenIdleStartsARun(t *testing.T) {
	argsFile, stdinFile := recordingClaude(t)
	_ = argsFile
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	var out struct{ Status string }
	do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/inject", s.ID), map[string]any{"text": "hello"}).json(t, &out)
	if out.Status != "queued" {
		t.Fatalf("status %q", out.Status)
	}
	waitFor(t, "queued run", func() bool {
		ms, _ := a.store.Messages(s.ID)
		return len(ms) == 2 && !a.runner.Running(s.ID)
	})
	if got := readPrompt(t, stdinFile); got != "hello" {
		t.Fatalf("prompt %q", got)
	}
	if r := do(t, h, "DELETE", fmt.Sprintf("/api/sessions/%d/queued/999", s.ID), nil); r.Code != 404 {
		t.Fatalf("delete missing: %d", r.Code)
	}
	_ = time.Second
}

func TestIsReplay(t *testing.T) {
	for line, want := range map[string]bool{
		`{"type":"user","isReplay":true,"message":{"content":"hi"}}`:                    true,
		`{"type": "user", "isReplay": true, "message": {"content": [{"type":"text"}]}}`: true,
		`{"type":"user","isReplay":false}`:                                              false,
		`{"type":"assistant","isReplay":true}`:                                          false,
		`{"type":"user","message":{"content":"isReplay"}}`:                              false,
	} {
		if got := isReplay([]byte(line)); got != want {
			t.Errorf("%s: %v", line, got)
		}
	}
}
