package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const chooseFolderScript = `on run argv
	tell me to activate
	try
		set f to choose folder with prompt (item 2 of argv) default location (POSIX file (item 1 of argv))
	on error number -128
		return ""
	end try
	return POSIX path of f
end run`

var errNoPicker = errors.New("the folder window only works on macOS; type the path instead")

var pickFolder = func(ctx context.Context, start, prompt string) (string, error) {
	if runtime.GOOS != "darwin" {
		return "", errNoPicker
	}
	cmd := exec.CommandContext(ctx, "osascript", "-", start, prompt)
	cmd.Stdin = strings.NewReader(chooseFolderScript)
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}

var pickMu sync.Mutex

func pickStart(dir string) string {
	p := filepath.Clean(expandHome(strings.TrimSpace(dir)))
	for p != "" && filepath.IsAbs(p) {
		if st, err := os.Stat(p); err == nil && st.IsDir() {
			return p
		}
		next := filepath.Dir(p)
		if next == p {
			break
		}
		p = next
	}
	return homeDir()
}

func (a *App) chooseFolder(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Start  string `json:"start"`
		Prompt string `json:"prompt"`
	}
	if err := decode(r, &req); err != nil {
		bad(w, "bad request body")
		return
	}
	prompt := strings.TrimSpace(req.Prompt)
	if prompt == "" || len(prompt) > 120 {
		prompt = "Choose a folder"
	}
	if !pickMu.TryLock() {
		http.Error(w, "a folder window is already open", http.StatusConflict)
		return
	}
	defer pickMu.Unlock()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()
	p, err := pickFolder(ctx, pickStart(req.Start), prompt)
	if errors.Is(err, errNoPicker) {
		http.Error(w, err.Error(), http.StatusNotImplemented)
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	if p == "" {
		writeJSON(w, map[string]string{"path": "", "display": ""})
		return
	}
	p = filepath.Clean(p)
	writeJSON(w, map[string]string{"path": p, "display": tildePath(p)})
}
