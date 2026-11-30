package main

import (
	"context"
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

const updateEvery = 6 * time.Hour

type updateInfo struct {
	Current   string `json:"current"`
	Latest    string `json:"latest"`
	Available bool   `json:"available"`
	CanApply  bool   `json:"can_apply"`
	Updating  bool   `json:"updating"`
}

type updater struct {
	mu       sync.Mutex
	latest   string
	updating bool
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
		if tag, err := latestTag(); err == nil {
			a.updates.mu.Lock()
			changed := a.updates.latest != tag
			a.updates.latest = tag
			a.updates.mu.Unlock()
			if changed && newerVersion(tag, version) {
				a.events.Send("update", tag)
			}
		}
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
	return updateInfo{
		Current:   version,
		Latest:    a.updates.latest,
		Available: newerVersion(a.updates.latest, version),
		CanApply:  runningAsAgent(),
		Updating:  a.updates.updating,
	}
}

var startUpdate = func(exe, logPath string) error {
	log, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer log.Close()
	cmd := exec.Command(exe, "update")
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
