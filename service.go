package main

import (
	"bytes"
	"encoding/xml"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

const agentLabel = "dev.khinetic"

var portWait = 5 * time.Second

var launchctl = func(args ...string) ([]byte, error) {
	return exec.Command("launchctl", args...).CombinedOutput()
}

func agentPath() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library", "LaunchAgents", agentLabel+".plist")
}

func agentTarget() string {
	return fmt.Sprintf("gui/%d/%s", os.Getuid(), agentLabel)
}

func xmlText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func agentPlist(exe string, cfg config, path string) string {
	var args strings.Builder
	for _, a := range []string{exe, "-addr", cfg.addr, "-data", cfg.dataDir, "-host", cfg.host} {
		fmt.Fprintf(&args, "\n    <string>%s</string>", xmlText(a))
	}
	logPath := xmlText(filepath.Join(cfg.dataDir, "khinetic.log"))
	return `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key>
  <string>` + agentLabel + `</string>
  <key>ProgramArguments</key>
  <array>` + args.String() + `
  </array>
  <key>EnvironmentVariables</key>
  <dict>
    <key>PATH</key>
    <string>` + xmlText(path) + `</string>
  </dict>
  <key>RunAtLoad</key>
  <true/>
  <key>KeepAlive</key>
  <dict>
    <key>SuccessfulExit</key>
    <false/>
  </dict>
  <key>ThrottleInterval</key>
  <integer>10</integer>
  <key>ProcessType</key>
  <string>Interactive</string>
  <key>StandardOutPath</key>
  <string>` + logPath + `</string>
  <key>StandardErrorPath</key>
  <string>` + logPath + `</string>
</dict>
</plist>
`
}

func agentPATH() string {
	home, _ := os.UserHomeDir()
	seen := map[string]bool{}
	var out []string
	add := func(dirs ...string) {
		for _, d := range dirs {
			if d != "" && !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	add(strings.Split(os.Getenv("PATH"), string(os.PathListSeparator))...)
	add(filepath.Join(home, ".local", "bin"), "/opt/homebrew/bin", "/usr/local/bin", "/usr/bin", "/bin", "/usr/sbin", "/sbin")
	return strings.Join(out, string(os.PathListSeparator))
}

func command(name string, args []string) error {
	switch name {
	case "version":
		fmt.Println("khinetic", version)
		return nil
	case "uninstall":
		return uninstallAgent()
	case "update":
		return updateCommand(args)
	}
	fs := flag.NewFlagSet("install", flag.ContinueOnError)
	var cfg config
	serverFlags(fs, &cfg)
	noOpen := fs.Bool("no-open", false, "do not open the browser when done")
	if err := fs.Parse(args); err != nil {
		return err
	}
	return installAgent(cfg, !*noOpen)
}

func installAgent(cfg config, open bool) error {
	if !localName(cfg.host) {
		return fmt.Errorf("-host %q must be localhost or end in .localhost", cfg.host)
	}
	if !localName(hostOnly(cfg.addr)) {
		return fmt.Errorf("-addr %q must listen on 127.0.0.1 or localhost", cfg.addr)
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	if err := os.MkdirAll(cfg.dataDir, 0o755); err != nil {
		return err
	}
	_, _ = launchctl("bootout", agentTarget())
	if err := waitPortFree(cfg.addr, portWait); err != nil {
		return err
	}
	path := agentPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(agentPlist(exe, cfg, agentPATH())), 0o644); err != nil {
		return err
	}
	if out, err := launchctl("bootstrap", fmt.Sprintf("gui/%d", os.Getuid()), path); err != nil {
		return fmt.Errorf("launchctl bootstrap: %v: %s", err, strings.TrimSpace(string(out)))
	}
	url := browserURL(cfg)
	if err := waitUp("http://"+cfg.addr+"/api/meta", 10*time.Second); err != nil {
		return fmt.Errorf("Khinetic did not start; see %s", filepath.Join(cfg.dataDir, "khinetic.log"))
	}
	fmt.Printf("Khinetic %s is running at %s\nIt starts when you log in. Remove it with: khinetic uninstall\n", version, url)
	if desktopAppInstalled() {
		fmt.Println("The Khinetic desktop app is installed; open it to use this server.")
	} else if err := writeApp(url); err != nil {
		fmt.Println("Could not add Khinetic.app to ~/Applications:", err)
	} else {
		fmt.Println("Open it any time from Khinetic in Launchpad or ~/Applications.")
	}
	if findClaude() == "" {
		fmt.Println("Claude Code was not found. Install it and run `claude` once to log in, or the agents can't work.")
	}
	if open {
		_ = exec.Command("open", url).Start()
	}
	return nil
}

func uninstallAgent() error {
	dataDir := defaultDataDir()
	if raw, err := os.ReadFile(agentPath()); err == nil {
		if d := plistArg(raw, "-data"); d != "" {
			dataDir = d
		}
	}
	_, _ = launchctl("bootout", agentTarget())
	err := os.Remove(agentPath())
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := removeApp(); err != nil {
		return err
	}
	fmt.Printf("Khinetic is stopped and won't start at login. Your data is still in %s.\n", dataDir)
	return nil
}

func plistArg(raw []byte, flag string) string {
	var doc struct {
		Strings []string `xml:"dict>array>string"`
	}
	if xml.Unmarshal(raw, &doc) != nil {
		return ""
	}
	for i, v := range doc.Strings {
		if v == flag && i+1 < len(doc.Strings) {
			return doc.Strings[i+1]
		}
	}
	return ""
}

func waitPortFree(addr string, d time.Duration) error {
	deadline := time.Now().Add(d)
	for {
		ln, err := net.Listen("tcp", addr)
		if err == nil {
			return ln.Close()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s is already in use; stop the program using it or pass -addr 127.0.0.1:<port>", addr)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func waitUp(url string, d time.Duration) error {
	client := &http.Client{Timeout: time.Second}
	deadline := time.Now().Add(d)
	for {
		res, err := client.Get(url)
		if err == nil {
			res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return errors.New("timed out")
		}
		time.Sleep(200 * time.Millisecond)
	}
}
