package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func recordingClaude(t *testing.T) (argsFile, stdinFile string) {
	dir := t.TempDir()
	argsFile, stdinFile = filepath.Join(dir, "args"), filepath.Join(dir, "stdin")
	fakeClaude(t, `cat > "`+stdinFile+`"
printf '%s\n' "$@" > "`+argsFile+`"
echo '{"type":"result","session_id":"sess-1","result":"ok"}'
`)
	return argsFile, stdinFile
}

func runOnce(t *testing.T, a *App, id int64, prompt string) {
	t.Helper()
	s, err := a.store.Session(id)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.runner.Run(context.Background(), s, prompt, func(string, any) {}); err != nil {
		t.Fatal(err)
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestRunIsLeanUnlessMySetup(t *testing.T) {
	argsFile, _ := recordingClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	runOnce(t, a, s.ID, "hi")
	if got := readFile(t, argsFile); !strings.Contains(got, "--strict-mcp-config\n--setting-sources\nproject,local\n") {
		t.Fatalf("lean flags missing:\n%s", got)
	}
	p.MySetup = true
	if _, err := a.store.SaveProject(p); err != nil {
		t.Fatal(err)
	}
	if got, _ := a.store.Project(p.ID); !got.MySetup {
		t.Fatal("my_setup not saved")
	}
	runOnce(t, a, s.ID, "hi")
	if got := readFile(t, argsFile); strings.Contains(got, "--strict-mcp-config") || strings.Contains(got, "--setting-sources") {
		t.Fatalf("my setup run still lean:\n%s", got)
	}
}

func TestMemoryIsSentOnceThenOnlyWhatIsNew(t *testing.T) {
	argsFile, stdinFile := recordingClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	if _, err := a.store.AddMemory(&p.ID, "Staging coupon is TEST100", "qa"); err != nil {
		t.Fatal(err)
	}
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)

	runOnce(t, a, s.ID, "first")
	if in := readFile(t, stdinFile); !strings.Contains(in, "TEST100") || !strings.HasSuffix(in, "first") {
		t.Fatalf("first prompt lacks memory:\n%s", in)
	}
	if args := readFile(t, argsFile); strings.Contains(args, "TEST100") {
		t.Fatal("memory leaked into the system prompt")
	}

	runOnce(t, a, s.ID, "second")
	if in := readFile(t, stdinFile); in != "second" {
		t.Fatalf("resumed prompt resent memory: %q", in)
	}

	if _, err := a.store.AddMemory(nil, "Reports go in tables", ""); err != nil {
		t.Fatal(err)
	}
	runOnce(t, a, s.ID, "third")
	in := readFile(t, stdinFile)
	if !strings.HasPrefix(in, "third") || !strings.Contains(in, "Reports go in tables") || strings.Contains(in, "TEST100") {
		t.Fatalf("new memory note wrong:\n%s", in)
	}
	runOnce(t, a, s.ID, "fourth")
	if in := readFile(t, stdinFile); in != "fourth" {
		t.Fatalf("new memory sent twice: %q", in)
	}
}

func TestMemoryBlockStaysInBudget(t *testing.T) {
	var mems []Memory
	for i := 1; i <= 200; i++ {
		mems = append(mems, Memory{ID: int64(i), Seq: int64(i), Content: strings.Repeat("long fact ", 80)})
	}
	text, top := memoryLines(mems, memoryBudget)
	if len(text) > memoryBudget+100 || !strings.Contains(text, "recall") || top != 200 {
		t.Fatalf("len %d top %d", len(text), top)
	}
}

func TestBoardTextIsCompact(t *testing.T) {
	var cards []Card
	for i := 1; i <= 30; i++ {
		col := "todo"
		if i > 5 {
			col = "done"
		}
		cards = append(cards, Card{ID: int64(i), Title: fmt.Sprintf("Card %d", i), Body: strings.Repeat("step ", 200), Column: col, Kind: "task", Priority: "normal", UpdatedAt: fmt.Sprintf("2026-11-%02d", i%28+1)})
	}
	all := boardText(cards, "", 0)
	if strings.Count(all, "\n- #") != 5+boardDoneLimit || !strings.Contains(all, "15 older done cards") || len(all) > 3000 {
		t.Fatalf("board:\n%s", all)
	}
	if done := boardText(cards, "done", 0); strings.Count(done, "\n- #") != 25 {
		t.Fatalf("done column should list all:\n%s", done)
	}
	if one := boardText(cards, "", 3); !strings.Contains(one, strings.Repeat("step ", 200)) {
		t.Fatal("card by id should be in full")
	}
	if missing := boardText(cards, "", 999); !strings.Contains(missing, "not on this board") {
		t.Fatal(missing)
	}
}

func TestRecallRanksAnyWord(t *testing.T) {
	mems := []Memory{{ID: 1, Content: "login lockout after 5 tries"}, {ID: 2, Content: "coupon TEST100 works on staging login"}, {ID: 3, Content: "unrelated"}}
	got := recallText(mems, "coupon login")
	if !strings.HasPrefix(got, "- #2") || !strings.Contains(got, "#1") || strings.Contains(got, "#3") {
		t.Fatalf("recall:\n%s", got)
	}
	if got := recallText(mems, "nothing"); got != "No matching memories." {
		t.Fatal(got)
	}
}

func TestPageTextPagesLongContent(t *testing.T) {
	content := strings.Repeat("ก", pageLimit+10)
	first := pageText("#1 Big", content, 0)
	if !strings.Contains(first, fmt.Sprintf("offset %d", pageLimit)) {
		t.Fatal("no next offset")
	}
	if rest := pageText("#1 Big", content, pageLimit); strings.Contains(rest, "offset") || strings.Count(rest, "ก") != 10 {
		t.Fatal("second page wrong")
	}
	if short := pageText("#2", "hi", 0); short != "#2\n\nhi" {
		t.Fatal(short)
	}
}

func TestGlobalMemoryComesFirst(t *testing.T) {
	pid := int64(1)
	text, _ := memoryLines([]Memory{{ID: 2, Seq: 2, ProjectID: &pid, Content: "project fact"}, {ID: 1, Seq: 1, Content: "global fact"}}, memoryBudget)
	if strings.Index(text, "global fact") > strings.Index(text, "project fact") {
		t.Fatal(text)
	}
}

func TestNewMemoryAfterForgetIsStillSent(t *testing.T) {
	_, stdinFile := recordingClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	old, _ := a.store.AddMemory(&p.ID, "Old fact", "")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	runOnce(t, a, s.ID, "first")
	if err := a.store.DeleteMemory(old.ID); err != nil {
		t.Fatal(err)
	}
	m, _ := a.store.AddMemory(&p.ID, "Replacement fact", "")
	if m.ID != old.ID {
		t.Logf("id not reused (%d vs %d); still checking", m.ID, old.ID)
	}
	runOnce(t, a, s.ID, "second")
	if in := readFile(t, stdinFile); !strings.Contains(in, "Replacement fact") {
		t.Fatalf("new memory lost after forget:\n%s", in)
	}
}

func TestStaleSessionStillResumes(t *testing.T) {
	argsFile, stdinFile := recordingClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	_, _ = a.store.AddMemory(&p.ID, "Some fact", "")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	runOnce(t, a, s.ID, "first")
	if err := a.runner.Run(context.Background(), s, "stale", func(string, any) {}); err != nil {
		t.Fatal(err)
	}
	if args := readFile(t, argsFile); !strings.Contains(args, "--resume\nsess-1") {
		t.Fatalf("stale session not resumed:\n%s", args)
	}
	if in := readFile(t, stdinFile); in != "stale" {
		t.Fatalf("stale session resent memory: %q", in)
	}
}
