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
	fakeClaude(t, `head -n 1 > "`+stdinFile+`"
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
	if in := readPrompt(t, stdinFile); !strings.Contains(in, "TEST100") || !strings.HasSuffix(in, "first") {
		t.Fatalf("first prompt lacks memory:\n%s", in)
	}
	if args := readFile(t, argsFile); strings.Contains(args, "TEST100") {
		t.Fatal("memory leaked into the system prompt")
	}

	runOnce(t, a, s.ID, "second")
	if in := readPrompt(t, stdinFile); in != "second" {
		t.Fatalf("resumed prompt resent memory: %q", in)
	}

	if _, err := a.store.AddMemory(nil, "Reports go in tables", ""); err != nil {
		t.Fatal(err)
	}
	runOnce(t, a, s.ID, "third")
	in := readPrompt(t, stdinFile)
	if !strings.HasPrefix(in, "third") || !strings.Contains(in, "Reports go in tables") || strings.Contains(in, "TEST100") {
		t.Fatalf("new memory note wrong:\n%s", in)
	}
	runOnce(t, a, s.ID, "fourth")
	if in := readPrompt(t, stdinFile); in != "fourth" {
		t.Fatalf("new memory sent twice: %q", in)
	}
}

func TestMemoryBlockStaysInBudget(t *testing.T) {
	var mems []Memory
	for i := 1; i <= 200; i++ {
		mems = append(mems, Memory{ID: int64(i), Seq: int64(i), Content: strings.Repeat("long fact ", 80)})
	}
	text, _, top := memoryLines(mems, memoryBudget)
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
	text, _, _ := memoryLines(globalsFirst([]Memory{{ID: 2, Seq: 2, ProjectID: &pid, Content: "project fact"}, {ID: 1, Seq: 1, Content: "global fact"}}), memoryBudget)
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
	if in := readPrompt(t, stdinFile); !strings.Contains(in, "Replacement fact") {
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
	if in := readPrompt(t, stdinFile); in != "stale" {
		t.Fatalf("stale session resent memory: %q", in)
	}
}

func TestNewMemoryOverBudgetArrivesNextTurn(t *testing.T) {
	_, stdinFile := recordingClaude(t)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	runOnce(t, a, s.ID, "first")
	for i := 0; i < 8; i++ {
		_, _ = a.store.AddMemory(&p.ID, fmt.Sprintf("Fact%d %s", i, strings.Repeat("x", 250)), "")
	}
	got := map[string]bool{}
	for turn := 0; turn < 4; turn++ {
		runOnce(t, a, s.ID, "turn")
		for i := 0; i < 8; i++ {
			if strings.Contains(readPrompt(t, stdinFile), fmt.Sprintf("Fact%d ", i)) {
				got[fmt.Sprintf("Fact%d", i)] = true
			}
		}
	}
	if len(got) != 8 {
		t.Fatalf("only %d of 8 new memories reached the agent", len(got))
	}
}

func TestFailedRunDoesNotMarkMemorySent(t *testing.T) {
	dir := t.TempDir()
	stdinFile, fail := filepath.Join(dir, "stdin"), filepath.Join(dir, "fail")
	fakeClaude(t, `head -n 1 > "`+stdinFile+`"
if [ -f "`+fail+`" ]; then echo 'not logged in' >&2; exit 1; fi
echo '{"type":"result","session_id":"sess-1","result":"ok"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	runOnce(t, a, s.ID, "first")
	_, _ = a.store.AddMemory(&p.ID, "Fresh fact", "")
	_ = os.WriteFile(fail, nil, 0o644)
	fs, _ := a.store.Session(s.ID)
	_ = a.runner.Run(context.Background(), fs, "broken", func(string, any) {})
	os.Remove(fail)
	runOnce(t, a, s.ID, "again")
	if in := readPrompt(t, stdinFile); !strings.Contains(in, "Fresh fact") {
		t.Fatalf("memory lost after failed run:\n%s", in)
	}
}

func TestLegacyMemoryRowsGetFreshSeq(t *testing.T) {
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	m1, _ := a.store.AddMemory(&p.ID, "one", "")
	if _, err := a.store.db.Exec(`INSERT INTO memories(project_id,content,tags,created_at) VALUES(?,?,?,?)`, p.ID, "from old build", "", now()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.db.Exec(`UPDATE memories SET seq = id + COALESCE((SELECT value FROM counters WHERE name='memory'), 0) WHERE seq=0`); err != nil {
		t.Fatal(err)
	}
	mems, _ := a.store.Memories(p.ID, "")
	for _, m := range mems {
		if m.Content == "from old build" && m.Seq <= m1.Seq {
			t.Fatalf("legacy seq %d not above %d", m.Seq, m1.Seq)
		}
	}
}

func TestUpgradedProjectsKeepTheirSetup(t *testing.T) {
	a := newTestApp(t)
	if _, err := a.store.db.Exec(`INSERT INTO projects(name,dir,emoji,permission_mode,model,chrome,created_at) VALUES('Old','','','acceptEdits','',0,?)`, now()); err != nil {
		t.Fatal(err)
	}
	ps, _ := a.store.Projects()
	for _, p := range ps {
		if p.Name == "Old" && !p.MySetup {
			t.Fatal("a project from before the switch should keep the full setup")
		}
	}
	if fresh := mustProject(t, a.store, "New"); fresh.MySetup {
		t.Fatal("new projects should start lean")
	}
}

func readPrompt(t *testing.T, path string) string {
	t.Helper()
	return promptOf(t, []byte(strings.TrimSpace(readFile(t, path))))
}
