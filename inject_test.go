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

func replay(v string) string {
	return `printf '%s\n' "$` + v + `" | sed 's/^{/{"isReplay": true, /'`
}

func steerableClaude(t *testing.T) (ready, second string) {
	dir := t.TempDir()
	ready, second = filepath.Join(dir, "ready"), filepath.Join(dir, "second")
	fakeClaude(t, `IFS= read -r first
`+replay("first")+`
echo '{"type":"system","subtype":"init","session_id":"s1"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Filling the form. "}}}'
touch "`+ready+`"
if IFS= read -r -t 5 line; then
  printf '%s\n' "$line" > "`+second+`"
  `+replay("line")+`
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
`+replay("first")+`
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

func TestReplayOf(t *testing.T) {
	cases := []struct {
		line          string
		content       string
		known, replay bool
	}{
		{`{"type":"user","isReplay":true,"message":{"content":"hi"}}`, "hi", true, true},
		{`{"type": "user", "isReplay": true, "message": {"content": [{"type":"text"}]}}`, "", false, true},
		{`{"type":"user","isReplay":false}`, "", false, false},
		{`{"type":"assistant","isReplay":true}`, "", false, false},
		{`{"type":"user","message":{"content":"isReplay"}}`, "", false, false},
	}
	for _, c := range cases {
		content, known, ok := replayOf([]byte(c.line))
		if content != c.content || known != c.known || ok != c.replay {
			t.Errorf("%s: %q %v %v", c.line, content, known, ok)
		}
	}
}

func TestBigMidRunMessageDoesNotBlockTheServer(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	fakeClaude(t, `IFS= read -r first
`+replay("first")+`
touch "`+ready+`"
sleep 1
echo '{"type":"result","session_id":"s1","result":"ok"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	done := make(chan error, 1)
	go func() { done <- a.runner.Run(context.Background(), s, "go", func(string, any) {}) }()
	waitFile(t, ready)
	go func() {
		big := strings.Repeat("x", 1<<20)
		_ = a.runner.Inject(s.ID, RunInput{Shown: "big", Prompt: big})
	}()
	time.Sleep(200 * time.Millisecond)
	ok := make(chan bool, 1)
	go func() { ok <- a.runner.Running(s.ID) }()
	select {
	case <-ok:
	case <-time.After(2 * time.Second):
		t.Fatal("runner lock held while writing to the agent")
	}
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("run did not finish")
	}
}

func TestLaterTurnSuccessClearsEarlierError(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	fakeClaude(t, `IFS= read -r first
`+replay("first")+`
touch "`+ready+`"
sleep 0.5
echo '{"type":"result","session_id":"s1","is_error":true,"result":"tool failed"}'
if IFS= read -r -t 5 line; then
  `+replay("line")+`
  echo '{"type":"result","session_id":"s1","result":"fixed"}'
fi
IFS= read -r -t 3 rest || true
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	ids := make(chan error, 1)
	go func() { ids <- a.runner.Run(context.Background(), s, "go", func(string, any) {}) }()
	waitFile(t, ready)
	_ = a.runner.Inject(s.ID, RunInput{Shown: "retry", Prompt: "retry"})
	if err := <-ids; err != nil {
		t.Fatalf("second turn succeeded but run failed: %v", err)
	}
}

func TestStopDoesNotRunUnreadMessages(t *testing.T) {
	dir := t.TempDir()
	ready := filepath.Join(dir, "ready")
	fakeClaude(t, `IFS= read -r first
`+replay("first")+`
touch "`+ready+`"
sleep 30
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	done := make(chan error, 1)
	go func() { done <- a.runner.Run(context.Background(), s, "go", func(string, any) {}) }()
	waitFile(t, ready)
	_ = a.runner.Inject(s.ID, RunInput{Shown: "use billing", Prompt: "use billing"})
	a.runner.Stop(s.ID)
	<-done
	time.Sleep(300 * time.Millisecond)
	if q, _ := a.store.Queued(s.ID); len(q) != 0 || a.runner.Running(s.ID) {
		t.Fatal("unread message ran after Stop")
	}
	ms, _ := a.store.Messages(s.ID)
	found := false
	for _, m := range ms {
		found = found || m.Content == "Not sent because you stopped the agent: use billing"
	}
	if !found {
		t.Fatalf("messages %+v", ms)
	}
}
