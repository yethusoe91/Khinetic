package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestUpdateRollsBackWhenNewVersionFails(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v9.9.9", []byte("broken binary"))
	serveRelease(t, rel)
	addr := rel.floor
	rel.floor = `[{"agents":[]}]`
	exe := oldExe(t)
	dataDir := t.TempDir()
	_ = os.MkdirAll(filepath.Dir(agentPath()), 0o755)
	if err := os.WriteFile(agentPath(), []byte(agentPlist(exe, config{addr: addr, dataDir: dataDir, host: "khinetic.localhost"}, "/bin")), 0o644); err != nil {
		t.Fatal(err)
	}

	var ran []string
	err := selfUpdate(updateOpts{exe: exe, reinstall: func(e string, _ []string) error {
		b, _ := os.ReadFile(e)
		ran = append(ran, string(b))
		if string(b) == "broken binary" {
			return errors.New("Khinetic did not start")
		}
		return nil
	}})
	if err == nil || !strings.Contains(err.Error(), "was put back") {
		t.Fatalf("want rollback error, got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatalf("exe after rollback = %q", got)
	}
	if strings.Join(ran, ",") != "broken binary,old" {
		t.Fatalf("reinstalls: %v", ran)
	}
	note, _ := os.ReadFile(filepath.Join(dataDir, updateFailedFile))
	if !strings.Contains(string(note), "v9.9.9 did not start") {
		t.Fatalf("failure note: %q", note)
	}

	a := newTestApp(t)
	a.loadUpdateFailure(dataDir)
	h := a.routes()
	var u updateInfo
	do(t, h, "GET", "/api/update", nil).json(t, &u)
	if !strings.Contains(u.Failed, "did not start") {
		t.Fatalf("failed not shown: %+v", u)
	}
	if _, err := os.Stat(filepath.Join(dataDir, updateFailedFile)); !os.IsNotExist(err) {
		t.Fatal("failure note kept after it was read")
	}
	u = updateInfo{}
	do(t, h, "POST", "/api/update/dismiss", nil).json(t, &u)
	if u.Failed != "" {
		t.Fatalf("dismiss: %+v", u)
	}

	if err := selfUpdate(updateOpts{exe: exe, force: true, reinstall: func(string, []string) error { return errors.New("nothing starts") }}); err == nil || !strings.Contains(err.Error(), "did not start again") {
		t.Fatalf("want double failure, got %v", err)
	}
}

func TestCheckForUpdatesNow(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v9.0.0", []byte("x"))
	serveRelease(t, rel)
	old := version
	version = "v0.5.0"
	t.Cleanup(func() { version = old })
	a := newTestApp(t)
	h := a.routes()

	var u updateInfo
	do(t, h, "GET", "/api/update", nil).json(t, &u)
	if u.Latest != "" || !u.CanCheck || u.CheckedAt != "" {
		t.Fatalf("before check: %+v", u)
	}
	do(t, h, "POST", "/api/update/check", nil).json(t, &u)
	if !u.Available || u.Latest != "v9.0.0" || u.CheckedAt == "" {
		t.Fatalf("after check: %+v", u)
	}
	rel.tag = "v9.1.0"
	do(t, h, "POST", "/api/update/check", nil).json(t, &u)
	if u.Latest != "v9.0.0" {
		t.Fatalf("second check right away should reuse the result: %+v", u)
	}
	a.updates.checked = a.updates.checked.Add(-checkAgainAfter)
	do(t, h, "POST", "/api/update/check", nil).json(t, &u)
	if u.Latest != "v9.1.0" {
		t.Fatalf("check after the pause: %+v", u)
	}

	version = "main-abc"
	if r := do(t, h, "POST", "/api/update/check", nil); r.Code != 409 {
		t.Fatalf("dev build check: %d", r.Code)
	}
}
