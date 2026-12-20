package main

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// chromeTest is the project Chrome mode that drives a normal Chrome Khinetic
// starts with its own data folder, so logins there last between runs and the
// user's own Chrome is never reachable.
const chromeTest = "test"

// testProfileDir is the test Chrome's data folder.
func testProfileDir(dataDir string) string {
	return filepath.Join(dataDir, "chrome-test-profile")
}

// chromeTestFallbackNote goes in the chat when the test Chrome can't start.
func chromeTestFallbackNote(err error) string {
	return fmt.Sprintf("Can't start the test Chrome (%v), using a separate test browser.", err)
}

// findChrome finds Google Chrome. A var so tests can stub it.
var findChrome = func() string {
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		"/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
		filepath.Join(home, "Applications/Google Chrome.app/Contents/MacOS/Google Chrome"),
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	for _, n := range []string{"google-chrome", "google-chrome-stable", "chromium"} {
		if p, err := exec.LookPath(n); err == nil {
			return p
		}
	}
	return ""
}

// testChromeArgs starts a normal (non-automation) Chrome: its own data
// folder, and Chrome picks a free debugging port and writes it to
// DevToolsActivePort in that folder. Chrome sets navigator.webdriver when the
// debugging port is on; AutomationControlled off keeps it false, like a
// person's Chrome, so sign-in pages don't refuse it.
func testChromeArgs(profile string) []string {
	return []string{
		"--user-data-dir=" + profile,
		"--remote-debugging-port=0",
		"--remote-debugging-address=127.0.0.1",
		"--no-first-run",
		"--no-default-browser-check",
		"--disable-blink-features=AutomationControlled",
	}
}

var testChromeMu sync.Mutex

// ensureTestChrome returns the debugging URL of the test Chrome, starting it
// if it isn't running. A var so tests can stub it.
var ensureTestChrome = func(dataDir string) (string, error) {
	testChromeMu.Lock()
	defer testChromeMu.Unlock()
	profile := testProfileDir(dataDir)
	if u, ok := testChromeURL(profile); ok {
		return u, nil
	}
	bin := findChrome()
	if bin == "" {
		return "", errors.New("Google Chrome not found")
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return "", err
	}
	_ = os.Remove(filepath.Join(profile, "DevToolsActivePort"))
	cmd := exec.Command(bin, testChromeArgs(profile)...)
	// Own process group: the test Chrome outlives the run and Khinetic.
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return "", err
	}
	go func() { _ = cmd.Wait() }()
	for deadline := time.Now().Add(20 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if u, ok := testChromeURL(profile); ok {
			return u, nil
		}
	}
	return "", errors.New("Chrome did not open its debugging port")
}

// testChromeURL reads the port the test Chrome wrote and checks it answers.
func testChromeURL(profile string) (string, bool) {
	raw, err := os.ReadFile(filepath.Join(profile, "DevToolsActivePort"))
	if err != nil {
		return "", false
	}
	port, err := strconv.Atoi(strings.TrimSpace(strings.SplitN(string(raw), "\n", 2)[0]))
	if err != nil || port <= 0 {
		return "", false
	}
	u := fmt.Sprintf("http://127.0.0.1:%d", port)
	c := http.Client{Timeout: 2 * time.Second}
	res, err := c.Get(u + "/json/version")
	if err != nil {
		return "", false
	}
	res.Body.Close()
	return u, res.StatusCode == http.StatusOK
}
