package main

import (
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const apiKeyFile = "anthropic-api-key"

var validAPIKey = regexp.MustCompile(`^sk-ant-[A-Za-z0-9_-]{20,250}$`)

func apiKeyPath(dataDir string) string { return filepath.Join(dataDir, apiKeyFile) }

func loadAPIKey(dataDir string) string {
	raw, err := os.ReadFile(apiKeyPath(dataDir))
	if err != nil {
		return ""
	}
	key := strings.TrimSpace(string(raw))
	if !validAPIKey.MatchString(key) {
		return ""
	}
	return key
}

func saveAPIKey(dataDir, key string) error {
	key = strings.TrimSpace(key)
	if !validAPIKey.MatchString(key) {
		return invalid("that doesn't look like a Claude API key (it starts with sk-ant-)")
	}
	tmp, err := os.CreateTemp(dataDir, "."+apiKeyFile+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.WriteString(key + "\n"); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), apiKeyPath(dataDir))
}

func clearAPIKey(dataDir string) error {
	err := os.Remove(apiKeyPath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func apiKeyHint(key string) string {
	if key == "" {
		return ""
	}
	return "sk-ant-…" + key[len(key)-4:]
}

func (a *App) apiKeyStatus(w http.ResponseWriter, r *http.Request) {
	key := loadAPIKey(a.runner.dataDir)
	writeJSON(w, map[string]any{"set": key != "", "hint": apiKeyHint(key), "mode": loadKeyMode(a.runner.dataDir)})
}

func (a *App) setAPIKey(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Key string `json:"key"`
	}
	if err := decode(r, &in); err != nil {
		badBody(w, err, "key required")
		return
	}
	if err := saveAPIKey(a.runner.dataDir, in.Key); err != nil {
		fail(w, err)
		return
	}
	a.apiKeyStatus(w, r)
}

func (a *App) deleteAPIKey(w http.ResponseWriter, r *http.Request) {
	if err := clearAPIKey(a.runner.dataDir); err != nil {
		fail(w, err)
		return
	}
	a.apiKeyStatus(w, r)
}

// Key modes: when agents bill the saved API key instead of the Claude login.
const (
	keyNever    = "subscription"
	keyOnLimit  = "on_limit"
	keyAlways   = "always"
	keyModeFile = "anthropic-api-mode"
)

func loadKeyMode(dataDir string) string {
	raw, _ := os.ReadFile(filepath.Join(dataDir, keyModeFile))
	switch m := strings.TrimSpace(string(raw)); m {
	case keyNever, keyAlways:
		return m
	}
	return keyOnLimit
}

func saveKeyMode(dataDir, mode string) error {
	switch mode {
	case keyNever, keyOnLimit, keyAlways:
	default:
		return invalid("mode must be subscription, on_limit or always")
	}
	return os.WriteFile(filepath.Join(dataDir, keyModeFile), []byte(mode+"\n"), 0o600)
}

// runKey is the key a run should bill: none means the Claude login. retry is
// true for the one re-run after the login hit its usage limit.
func runKey(mode, key string, retry bool) string {
	if mode == keyAlways || mode == keyOnLimit && retry {
		return key
	}
	return ""
}

var limitHit = regexp.MustCompile(`(?i)(you've hit your (usage )?limit|usage limit reached|claude ai usage limit|(5-hour|weekly|opus|sonnet|fable) limit reached|out of extra usage)`)

// isUsageLimit reports whether claude's error text says the subscription ran
// out (5-hour or weekly limit), as opposed to any other failure.
func isUsageLimit(msg string) bool {
	return limitHit.MatchString(strings.ReplaceAll(msg, "’", "'"))
}

const limitNote = "Subscription limit reached, using API key"

func (a *App) setKeyMode(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
	}
	if err := decode(r, &in); err != nil {
		badBody(w, err, "mode required")
		return
	}
	if err := saveKeyMode(a.runner.dataDir, in.Mode); err != nil {
		fail(w, err)
		return
	}
	a.apiKeyStatus(w, r)
}
