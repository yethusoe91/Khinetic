package main

import (
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestAgentPlistIsValid(t *testing.T) {
	cfg := config{addr: "127.0.0.1:7790", dataDir: "/Users/a & b/.khinetic", host: "khinetic.localhost"}
	p := agentPlist("/Users/a & b/.local/bin/khinetic", cfg, "/usr/bin:/bin")
	path := filepath.Join(t.TempDir(), "a.plist")
	if err := os.WriteFile(path, []byte(p), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := exec.LookPath("plutil"); err != nil {
		t.Skip("plutil not available")
	}
	if out, err := exec.Command("plutil", "-lint", path).CombinedOutput(); err != nil {
		t.Fatalf("plutil: %s\n%s", out, p)
	}
	out, err := exec.Command("plutil", "-extract", "ProgramArguments", "json", "-o", "-", path).Output()
	if err != nil {
		t.Fatal(err)
	}
	want := `["\/Users\/a & b\/.local\/bin\/khinetic","-addr","127.0.0.1:7790","-data","\/Users\/a & b\/.khinetic","-host","khinetic.localhost"]`
	if strings.TrimSpace(string(out)) != want {
		t.Fatalf("args: %s", out)
	}
	if got := plistArg([]byte(p), "-data"); got != "/Users/a & b/.khinetic" {
		t.Fatalf("plistArg: %q", got)
	}
	if !strings.Contains(p, "<string>/Users/a &amp; b/.khinetic/khinetic.log</string>") {
		t.Fatalf("log path not escaped:\n%s", p)
	}
}

func TestInstallRefusesBusyPortAndBadNames(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var calls [][]string
	old := launchctl
	launchctl = func(args ...string) ([]byte, error) { calls = append(calls, args); return nil, nil }
	t.Cleanup(func() { launchctl = old })
	oldWait := portWait
	portWait = 300 * time.Millisecond
	t.Cleanup(func() { portWait = oldWait })

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	cfg := config{addr: ln.Addr().String(), dataDir: t.TempDir(), host: "khinetic.localhost"}
	err = installAgent(cfg, false)
	if err == nil || !strings.Contains(err.Error(), "already in use") {
		t.Fatalf("busy port: %v", err)
	}
	if _, err := os.Stat(agentPath()); !os.IsNotExist(err) {
		t.Fatal("plist written although the port was busy")
	}
	for _, c := range calls {
		if c[0] == "bootstrap" {
			t.Fatal("bootstrapped although the port was busy")
		}
	}

	for _, bad := range []config{
		{addr: "127.0.0.1:7790", dataDir: t.TempDir(), host: "khinetic.workspace"},
		{addr: "0.0.0.0:7790", dataDir: t.TempDir(), host: "khinetic.localhost"},
	} {
		if err := installAgent(bad, false); err == nil {
			t.Fatalf("accepted %+v", bad)
		}
	}
}

func TestUninstallRemovesPlist(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var calls [][]string
	old := launchctl
	launchctl = func(args ...string) ([]byte, error) { calls = append(calls, args); return nil, nil }
	t.Cleanup(func() { launchctl = old })
	if err := os.MkdirAll(filepath.Dir(agentPath()), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(agentPath(), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := uninstallAgent(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(agentPath()); !os.IsNotExist(err) {
		t.Fatal("plist kept")
	}
	if len(calls) != 1 || calls[0][0] != "bootout" || !strings.HasSuffix(calls[0][1], "/"+agentLabel) {
		t.Fatalf("launchctl calls: %v", calls)
	}
	if err := uninstallAgent(); err != nil {
		t.Fatalf("second uninstall: %v", err)
	}
}

func TestLocalNameAndURL(t *testing.T) {
	for host, want := range map[string]bool{
		"localhost": true, "khinetic.localhost": true, "KHINETIC.LOCALHOST.": true, "127.0.0.1": true, "::1": true, "127.0.0.2": true,
		"khinetic.workspace": false, "localhost.evil.test": false, "evillocalhost": false, "0.0.0.0": false, "192.168.1.5": false, "": false,
	} {
		if got := localName(host); got != want {
			t.Errorf("localName(%q) = %v", host, got)
		}
	}
	for _, c := range []struct{ addr, host, want string }{
		{"127.0.0.1:7790", "khinetic.localhost", "http://khinetic.localhost:7790"},
		{"127.0.0.1:80", "khinetic.localhost", "http://khinetic.localhost"},
		{"127.0.0.1:7799", "", "http://khinetic.localhost:7799"},
	} {
		if got := browserURL(config{addr: c.addr, host: c.host}); got != c.want {
			t.Errorf("browserURL(%s, %s) = %s", c.addr, c.host, got)
		}
	}
}
