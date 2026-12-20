package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsUsageLimit(t *testing.T) {
	for _, msg := range []string{
		"You've hit your limit · resets 3pm (Asia/Bangkok)",
		"You’ve hit your usage limit",
		"Claude AI usage limit reached|1767225600",
		"Weekly limit reached ∙ resets Mon 10am",
		"5-hour limit reached ∙ resets 2am",
		"Opus weekly limit reached",
		"You're out of extra usage",
	} {
		if !isUsageLimit(msg) {
			t.Errorf("missed limit: %q", msg)
		}
	}
	for _, msg := range []string{
		"Credit balance is too low",
		"API Error: 529 overloaded",
		"Context limit reached",
		"exit status 1",
		"",
	} {
		if isUsageLimit(msg) {
			t.Errorf("false limit: %q", msg)
		}
	}
}

func TestRunKeyByMode(t *testing.T) {
	cases := []struct {
		mode  string
		retry bool
		want  string
	}{
		{keyNever, false, ""}, {keyNever, true, ""},
		{keyOnLimit, false, ""}, {keyOnLimit, true, "k"},
		{keyAlways, false, "k"}, {keyAlways, true, "k"},
	}
	for _, c := range cases {
		if got := runKey(c.mode, "k", c.retry); got != c.want {
			t.Errorf("%s retry=%v: got %q", c.mode, c.retry, got)
		}
	}
	dir := t.TempDir()
	if m := loadKeyMode(dir); m != keyOnLimit {
		t.Fatalf("default mode %q", m)
	}
	if err := saveKeyMode(dir, "sometimes"); err == nil {
		t.Fatal("bad mode saved")
	}
	if err := saveKeyMode(dir, keyNever); err != nil || loadKeyMode(dir) != keyNever {
		t.Fatalf("save: %v %q", err, loadKeyMode(dir))
	}
}

const testKey = "sk-ant-api03-xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxabcd"

// limitedClaude fakes a claude that is out of subscription usage (always, or
// never when limited is false) but works on an API key. Each call appends
// "key" or "sub" to the returned log.
func limitedClaude(t *testing.T, keyLimited bool) string {
	t.Helper()
	log := filepath.Join(t.TempDir(), "calls")
	keyResult := `echo '{"type":"result","session_id":"k1","result":"done on key"}'`
	if keyLimited {
		keyResult = `echo '{"type":"result","is_error":true,"result":"You'"'"'ve hit your limit"}'; exit 1`
	}
	fakeClaude(t, `head -n 1 >/dev/null
case "$*" in *--resume*) echo resume >> "`+log+`" ;; esac
if [ -n "$ANTHROPIC_API_KEY" ]; then
  echo key >> "`+log+`"
  `+keyResult+`
else
  echo sub >> "`+log+`"
  echo '{"type":"system","session_id":"sub-1"}'
  echo '{"type":"result","session_id":"sub-1","is_error":true,"result":"You'"'"'ve hit your limit · resets 3pm"}'
  exit 1
fi
`)
	return log
}

func keyApp(t *testing.T, mode string) (*App, Session) {
	t.Helper()
	a := newTestApp(t)
	if err := saveAPIKey(a.runner.dataDir, testKey); err != nil {
		t.Fatal(err)
	}
	if mode != "" {
		if err := saveKeyMode(a.runner.dataDir, mode); err != nil {
			t.Fatal(err)
		}
	}
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	return a, s
}

func calls(t *testing.T, log string) string {
	t.Helper()
	raw, _ := os.ReadFile(log)
	return strings.Join(strings.Fields(string(raw)), ",")
}

func TestLimitRetriesOnceOnKey(t *testing.T) {
	log := limitedClaude(t, false)
	a, s := keyApp(t, "")
	var events []string
	err := a.runner.Run(context.Background(), s, "test the cart", func(ev string, d any) {
		if ev == "system" {
			events = append(events, fmt.Sprint(d))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if got := calls(t, log); got != "sub,key" {
		t.Fatalf("calls %s", got)
	}
	if len(events) != 1 || !strings.Contains(events[0], limitNote) {
		t.Fatalf("note events %v", events)
	}
	ms, _ := a.store.Messages(s.ID)
	var roles []string
	for _, m := range ms {
		roles = append(roles, m.Role+":"+m.Content)
	}
	want := "user:test the cart|system:" + limitNote + "|assistant:done on key"
	if got := strings.Join(roles, "|"); got != want {
		t.Fatalf("messages\n got %s\nwant %s", got, want)
	}
	if fresh, _ := a.store.Session(s.ID); fresh.ClaudeID != "k1" {
		t.Fatalf("claude id %q", fresh.ClaudeID)
	}

	// No sticky state: the next message tries the subscription first again,
	// resuming the chat the key run left.
	os.Remove(log)
	if err := a.runner.Run(context.Background(), s, "again", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	if got := calls(t, log); got != "resume,sub,resume,key" {
		t.Fatalf("second run calls %s", got)
	}
}

func TestLimitOnKeyToo(t *testing.T) {
	log := limitedClaude(t, true)
	a, s := keyApp(t, keyOnLimit)
	err := a.runner.Run(context.Background(), s, "hi", func(string, any) {})
	if err == nil || !isUsageLimit(err.Error()) {
		t.Fatalf("want limit error, got %v", err)
	}
	if got := calls(t, log); got != "sub,key" {
		t.Fatalf("want exactly one retry, calls %s", got)
	}
}

func TestSubscriptionOnlyDoesNotRetry(t *testing.T) {
	log := limitedClaude(t, false)
	a, s := keyApp(t, keyNever)
	if err := a.runner.Run(context.Background(), s, "hi", func(string, any) {}); err == nil {
		t.Fatal("want limit error")
	}
	if got := calls(t, log); got != "sub" {
		t.Fatalf("calls %s", got)
	}
	ms, _ := a.store.Messages(s.ID)
	for _, m := range ms {
		if m.Role == "system" {
			t.Fatalf("unexpected note %q", m.Content)
		}
	}
}

func TestAPIKeyAlwaysSkipsSubscription(t *testing.T) {
	log := limitedClaude(t, false)
	a, s := keyApp(t, keyAlways)
	if err := a.runner.Run(context.Background(), s, "hi", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	if got := calls(t, log); got != "key" {
		t.Fatalf("calls %s", got)
	}
}

func TestNoKeyNoRetry(t *testing.T) {
	log := limitedClaude(t, false)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	if err := a.runner.Run(context.Background(), s, "hi", func(string, any) {}); err == nil {
		t.Fatal("want limit error")
	}
	if got := calls(t, log); got != "sub" {
		t.Fatalf("calls %s", got)
	}
}

func TestSideQuestionRetriesOnKey(t *testing.T) {
	log := filepath.Join(t.TempDir(), "calls")
	fakeClaude(t, `cat >/dev/null
if [ -n "$ANTHROPIC_API_KEY" ]; then
  echo key >> "`+log+`"
  echo '{"type":"result","is_error":false,"result":"On the cart page."}'
else
  echo sub >> "`+log+`"
  echo '{"type":"result","is_error":true,"result":"Weekly limit reached ∙ resets Mon 10am"}'
  exit 1
fi
`)
	a, s := keyApp(t, "")
	res, err := a.runner.Side(context.Background(), s, "where are you?")
	if err != nil || res.A != "On the cart page." {
		t.Fatalf("side: %+v %v", res, err)
	}
	if got := calls(t, log); got != "sub,key" {
		t.Fatalf("calls %s", got)
	}
}
