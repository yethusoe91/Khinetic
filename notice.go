package main

import (
	"context"
	"encoding/json"
	"encoding/xml"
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

const (
	updateEvery        = 6 * time.Hour
	checkAgainAfter    = 20 * time.Second
	updateFailedFile   = "update-failed.txt"
	updateProgressFile = "update-progress.json"
)

type updateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	CanApply  bool   `json:"can_apply"`
	Updating  bool   `json:"updating"`
	Failed    string `json:"failed,omitempty"`
	CanCheck  bool   `json:"can_check"`
	CheckedAt string `json:"checked_at,omitempty"`
	Got       int64  `json:"got,omitempty"`
	Total     int64  `json:"total,omitempty"`
}

type updater struct {
	mu       sync.Mutex
	latest   string
	updating bool
	failed   string
	checked  time.Time
}

func (a *App) loadUpdateFailure(dataDir string) {
	path := filepath.Join(dataDir, updateFailedFile)
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = os.Remove(path)
	a.updates.mu.Lock()
	a.updates.failed = strings.TrimSpace(string(raw))
	a.updates.mu.Unlock()
}

func (a *App) checkNow() error {
	tag, err := latestTag()
	if err != nil {
		return err
	}
	a.updates.mu.Lock()
	changed := a.updates.latest != tag
	a.updates.latest = tag
	a.updates.checked = time.Now()
	a.updates.mu.Unlock()
	if changed && newerVersion(tag, version) {
		a.events.Send("update", tag)
	}
	return nil
}

func semver(v string) ([3]int, bool) {
	var out [3]int
	parts := strings.Split(strings.TrimPrefix(v, "v"), ".")
	if !strings.HasPrefix(v, "v") || len(parts) != 3 {
		return out, false
	}
	for i, p := range parts {
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

func newerVersion(latest, current string) bool {
	l, ok1 := semver(latest)
	c, ok2 := semver(current)
	if !ok1 || !ok2 {
		return false
	}
	for i := range l {
		if l[i] != c[i] {
			return l[i] > c[i]
		}
	}
	return false
}

func (a *App) checkUpdates(ctx context.Context) {
	if _, ok := semver(version); !ok {
		return
	}
	for {
		_ = a.checkNow()
		select {
		case <-ctx.Done():
			return
		case <-time.After(updateEvery):
		}
	}
}

func installedExe() string {
	raw, err := os.ReadFile(agentPath())
	if err != nil {
		return ""
	}
	var doc struct {
		Strings []string `xml:"dict>array>string"`
	}
	if xml.Unmarshal(raw, &doc) != nil || len(doc.Strings) == 0 {
		return ""
	}
	return doc.Strings[0]
}

func runningAsAgent() bool {
	exe, err := os.Executable()
	if err != nil {
		return false
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return false
	}
	return installedExe() == exe
}

func (a *App) updateInfo() updateInfo {
	a.updates.mu.Lock()
	defer a.updates.mu.Unlock()
	_, release := semver(version)
	info := updateInfo{
		Current:   version,
		Latest:    a.updates.latest,
		Available: newerVersion(a.updates.latest, version),
		CanApply:  runningAsAgent(),
		Updating:  a.updates.updating,
		Failed:    a.updates.failed,
		CanCheck:  release,
	}
	if !a.updates.checked.IsZero() {
		info.CheckedAt = a.updates.checked.UTC().Format(time.RFC3339)
	}
	if info.Updating {
		var p downloadProgress
		if raw, err := os.ReadFile(filepath.Join(a.runner.dataDir, updateProgressFile)); err == nil && json.Unmarshal(raw, &p) == nil {
			info.Got, info.Total = p.Got, p.Total
		}
	}
	return info
}

var startUpdate = func(exe, logPath string) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(exe, "update")
	cmd.Env = append(os.Environ(), progressEnv+"="+filepath.Join(filepath.Dir(logPath), updateProgressFile))
	cmd.Stdout, cmd.Stderr = log, log
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}

func (a *App) updateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/update", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, a.updateInfo())
	})
	mux.HandleFunc("POST /api/update/check", func(w http.ResponseWriter, r *http.Request) {
		if _, ok := semver(version); !ok {
			http.Error(w, "This is a development build; it doesn't check for releases.", http.StatusConflict)
			return
		}
		a.updates.mu.Lock()
		recent := time.Since(a.updates.checked) < checkAgainAfter
		a.updates.mu.Unlock()
		if !recent {
			if err := a.checkNow(); err != nil {
				http.Error(w, err.Error(), http.StatusBadGateway)
				return
			}
		}
		writeJSON(w, a.updateInfo())
	})
	mux.HandleFunc("POST /api/update/dismiss", func(w http.ResponseWriter, r *http.Request) {
		a.updates.mu.Lock()
		a.updates.failed = ""
		a.updates.mu.Unlock()
		writeJSON(w, a.updateInfo())
	})
	mux.HandleFunc("POST /api/update", func(w http.ResponseWriter, r *http.Request) {
		info := a.updateInfo()
		switch {
		case !info.Available:
			http.Error(w, "Khinetic is up to date", http.StatusConflict)
			return
		case !info.CanApply:
			http.Error(w, "This copy isn't the installed one. Run khinetic update in Terminal.", http.StatusConflict)
			return
		case len(a.runner.Active()) > 0:
			http.Error(w, "Agents are working. Update when they finish.", http.StatusConflict)
			return
		}
		a.updates.mu.Lock()
		if a.updates.updating {
			a.updates.mu.Unlock()
			http.Error(w, "An update is already running", http.StatusConflict)
			return
		}
		a.updates.updating = true
		a.updates.mu.Unlock()
		if err := startUpdate(installedExe(), filepath.Join(a.runner.dataDir, "khinetic.log")); err != nil {
			a.updates.mu.Lock()
			a.updates.updating = false
			a.updates.mu.Unlock()
			fail(w, err)
			return
		}
		writeJSON(w, map[string]string{"status": "updating", "to": info.Latest})
	})
}
