package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestNewerVersion(t *testing.T) {
	for _, c := range []struct {
		latest, current string
		want            bool
	}{
		{"v0.3.0", "v0.2.0", true}, {"v0.10.0", "v0.9.9", true}, {"v1.0.0", "v0.99.0", true},
		{"v0.2.0", "v0.2.0", false}, {"v0.1.9", "v0.2.0", false}, {"v0.3.0", "dev", false},
		{"v0.3.0", "main-abc", false}, {"", "v0.2.0", false}, {"v0.3", "v0.2.0", false},
	} {
		if got := newerVersion(c.latest, c.current); got != c.want {
			t.Errorf("%s vs %s: %v", c.latest, c.current, got)
		}
	}
}

func TestUpdateNotice(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v9.0.0", []byte("x"))
	serveRelease(t, rel)
	old := version
	version = "v0.2.0"
	t.Cleanup(func() { version = old })
	a := newTestApp(t)
	h := a.routes()

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	a.checkUpdates(ctx)
	var u updateInfo
	do(t, h, "GET", "/api/update", nil).json(t, &u)
	if !u.Available || u.Latest != "v9.0.0" || u.Current != "v0.2.0" || u.CanApply {
		t.Fatalf("info %+v", u)
	}
	if r := do(t, h, "POST", "/api/update", nil); r.Code != 409 {
		t.Fatalf("not installed copy should refuse: %d", r.Code)
	}

	exe, _ := os.Executable()
	exe, _ = filepath.EvalSymlinks(exe)
	_ = os.MkdirAll(filepath.Dir(agentPath()), 0o755)
	if err := os.WriteFile(agentPath(), []byte(agentPlist(exe, config{addr: "127.0.0.1:1", dataDir: t.TempDir(), host: "khinetic.localhost"}, "/bin")), 0o644); err != nil {
		t.Fatal(err)
	}
	var started string
	oldStart := startUpdate
	startUpdate = func(e, _ string) error { started = e; return nil }
	t.Cleanup(func() { startUpdate = oldStart })

	a.runner.mu.Lock()
	a.runner.runs[42] = &RunState{SessionID: 42}
	a.runner.mu.Unlock()
	if r := do(t, h, "POST", "/api/update", nil); r.Code != 409 {
		t.Fatalf("should refuse while agents work: %d", r.Code)
	}
	a.runner.mu.Lock()
	delete(a.runner.runs, 42)
	a.runner.mu.Unlock()

	if r := do(t, h, "POST", "/api/update", nil); r.Code != 200 || started != exe {
		t.Fatalf("update: %d %s started=%q", r.Code, r.Body, started)
	}
	if r := do(t, h, "POST", "/api/update", nil); r.Code != 409 {
		t.Fatalf("second update should refuse: %d", r.Code)
	}
	if err := os.WriteFile(filepath.Join(a.runner.dataDir, updateProgressFile), []byte(`{"got":5,"total":20}`), 0o600); err != nil {
		t.Fatal(err)
	}
	do(t, h, "GET", "/api/update", nil).json(t, &u)
	if !u.Updating || u.Got != 5 || u.Total != 20 {
		t.Fatalf("progress not reported: %+v", u)
	}

	version = "v9.0.0"
	a.updates.updating = false
	do(t, h, "GET", "/api/update", nil).json(t, &u)
	if u.Available {
		t.Fatal("current version shown as update")
	}
}

func TestDevBuildsDoNotCheck(t *testing.T) {
	old := githubURL
	githubURL = "http://127.0.0.1:1"
	t.Cleanup(func() { githubURL = old })
	a := newTestApp(t)
	a.checkUpdates(context.Background())
	if a.updates.latest != "" {
		t.Fatal("dev build checked for updates")
	}
}
