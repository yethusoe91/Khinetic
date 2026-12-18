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
	writeJSON(w, map[string]any{"set": key != "", "hint": apiKeyHint(key)})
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
