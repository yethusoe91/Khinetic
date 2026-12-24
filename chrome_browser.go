package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
)

const (
	browserFile        = "chrome-browser.json"
	selectBrowserTool  = "mcp__claude-in-chrome__select_browser"
	listBrowsersTool   = "mcp__claude-in-chrome__list_connected_browsers"
	browserNameMaxLen  = 40
	browserHintIDChars = 8
)

var (
	validDeviceID   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9-]{7,63}$`)
	unsafeNameChars = regexp.MustCompile(`[^\p{L}\p{N} ._-]+`)
)

type savedBrowser struct {
	Machine  string `json:"machine"`
	DeviceID string `json:"device_id"`
	Name     string `json:"name"`
}

var machineID = sync.OnceValue(func() string {
	if out, err := exec.Command("/usr/sbin/sysctl", "-n", "kern.uuid").Output(); err == nil {
		if id := strings.TrimSpace(string(out)); id != "" {
			return id
		}
	}
	if raw, err := os.ReadFile("/etc/machine-id"); err == nil {
		if id := strings.TrimSpace(string(raw)); id != "" {
			return id
		}
	}
	host, _ := os.Hostname()
	return host
})

func browserPath(dataDir string) string { return filepath.Join(dataDir, browserFile) }

func cleanBrowserName(name string) string {
	name = strings.TrimSpace(unsafeNameChars.ReplaceAllString(name, " "))
	return clip(strings.Join(strings.Fields(name), " "), browserNameMaxLen)
}

func loadBrowser(dataDir string) (savedBrowser, bool) {
	raw, err := os.ReadFile(browserPath(dataDir))
	if err != nil {
		return savedBrowser{}, false
	}
	var b savedBrowser
	if json.Unmarshal(raw, &b) != nil || !validDeviceID.MatchString(b.DeviceID) {
		return savedBrowser{}, false
	}
	if id := machineID(); id == "" || b.Machine != id {
		return savedBrowser{}, false
	}
	b.Name = cleanBrowserName(b.Name)
	return b, true
}

func saveBrowser(dataDir, deviceID, name string) error {
	if !validDeviceID.MatchString(deviceID) {
		return invalid("that isn't a browser id")
	}
	raw, err := json.Marshal(savedBrowser{Machine: machineID(), DeviceID: deviceID, Name: cleanBrowserName(name)})
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dataDir, "."+browserFile+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(append(raw, '\n')); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), browserPath(dataDir))
}

func clearBrowser(dataDir string) error {
	err := os.Remove(browserPath(dataDir))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

func browserHint(dataDir string) string {
	b, ok := loadBrowser(dataDir)
	if !ok {
		return "\n\nBrowser choice: if several browsers are connected and exactly one of them has onThisComputer true, call select_browser with its deviceId without asking the user. Otherwise ask the user as usual."
	}
	label := b.DeviceID
	if b.Name != "" {
		label = fmt.Sprintf("%s (named %q)", b.DeviceID, b.Name)
	}
	return fmt.Sprintf("\n\nBrowser choice: the user already chose the browser to use on this computer, deviceId %s. Before your first browser action, call select_browser with exactly that deviceId. Do not ask which browser to use, and do not call list_connected_browsers or switch_browser first. Never select a different browser unless the user asks for one in this chat. If select_browser fails, tell the user and ask them to choose as usual.", label)
}

func deviceIDOf(input json.RawMessage) string {
	var in struct {
		DeviceID string `json:"deviceId"`
	}
	_ = json.Unmarshal(input, &in)
	return in.DeviceID
}

func listedBrowsers(text string) map[string]string {
	start := strings.Index(text, "[")
	if start < 0 {
		return nil
	}
	var list []struct {
		DeviceID string `json:"deviceId"`
		Name     string `json:"name"`
	}
	if json.NewDecoder(strings.NewReader(text[start:])).Decode(&list) != nil {
		return nil
	}
	out := map[string]string{}
	for _, b := range list {
		if validDeviceID.MatchString(b.DeviceID) {
			out[b.DeviceID] = cleanBrowserName(b.Name)
		}
	}
	return out
}

func (r *Runner) noteBrowser(c toolCall, res toolResult) {
	switch c.name {
	case listBrowsersTool:
		if res.IsError {
			return
		}
		names := listedBrowsers(res.text())
		for id, name := range names {
			r.browserNames.Store(id, name)
		}
		if b, ok := loadBrowser(r.dataDir); ok {
			if name, listed := names[b.DeviceID]; listed && name != b.Name {
				_ = saveBrowser(r.dataDir, b.DeviceID, name)
			}
		}
	case selectBrowserTool:
		id := deviceIDOf(c.input)
		saved, ok := loadBrowser(r.dataDir)
		if res.IsError {
			if ok && saved.DeviceID == id {
				_ = clearBrowser(r.dataDir)
			}
			return
		}
		if ok {
			return
		}
		name, _ := r.browserNames.Load(id)
		label, _ := name.(string)
		_ = saveBrowser(r.dataDir, id, label)
	}
}

func browserStatus(dataDir string) map[string]any {
	b, ok := loadBrowser(dataDir)
	if !ok {
		return map[string]any{"set": false}
	}
	return map[string]any{"set": true, "name": b.Name, "hint": clip(b.DeviceID, browserHintIDChars)}
}

func (a *App) chromeBrowserStatus(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, browserStatus(a.runner.dataDir))
}

func (a *App) forgetChromeBrowser(w http.ResponseWriter, r *http.Request) {
	if err := clearBrowser(a.runner.dataDir); err != nil {
		fail(w, err)
		return
	}
	a.chromeBrowserStatus(w, r)
}
