package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunLoadsProjectPluginOnlyForItsProject(t *testing.T) {
	argsFile := filepath.Join(t.TempDir(), "args")
	fakeClaude(t, `head -n 1 >/dev/null
printf '%s\n' "$@" > "`+argsFile+`"
echo '{"type":"result","session_id":"x","result":"ok"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	q := mustProject(t, a.store, "Other")
	if _, err := projectSkills(a.runner.dataDir, p.ID).Save(Skill{Name: "shop-setup", Description: "Shop", Body: "x"}); err != nil {
		t.Fatal(err)
	}
	run := func(pid int64) string {
		s, _ := a.store.CreateSession(pid, "New chat", "qa", nil)
		if err := a.runner.Run(context.Background(), s, "hi", func(string, any) {}); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(argsFile)
		return string(raw)
	}
	pp := projectPluginDir(a.runner.dataDir, p.ID)
	if got := run(p.ID); strings.Count(got, "--plugin-dir") != 2 || !strings.Contains(got, pp+"\n") {
		t.Fatalf("project run args:\n%s", got)
	}
	if got := run(q.ID); strings.Count(got, "--plugin-dir") != 1 || strings.Contains(got, pp) {
		t.Fatalf("other project args:\n%s", got)
	}
}
