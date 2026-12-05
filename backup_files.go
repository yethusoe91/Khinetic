package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	filesKeepGone      = 35 * 24 * time.Hour
	goneFile           = ".gone.json"
	backupSettingsFile = "backup-settings.json"
	copyFolderName     = "Khinetic Backups"
)

type BackupSettings struct {
	CopyTo string `json:"copy_to"`
}

type CopyStatus struct {
	At    string `json:"at,omitempty"`
	Error string `json:"error,omitempty"`
}

func (b *Backups) dataDir() string      { return filepath.Dir(b.dir) }
func (b *Backups) attachDir() string    { return filepath.Join(b.dataDir(), "attachments") }
func (b *Backups) filesDir() string     { return filepath.Join(b.dir, "files") }
func (b *Backups) settingsPath() string { return filepath.Join(b.dataDir(), backupSettingsFile) }

func (b *Backups) settings() BackupSettings {
	var s BackupSettings
	if raw, err := os.ReadFile(b.settingsPath()); err == nil {
		_ = json.Unmarshal(raw, &s)
	}
	return s
}

func (b *Backups) saveSettings(s BackupSettings) error {
	raw, _ := json.MarshalIndent(s, "", "  ")
	tmp := b.settingsPath() + ".part"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, b.settingsPath())
}

func copyFileAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

func sameSize(a, b string) bool {
	x, err1 := os.Stat(a)
	y, err2 := os.Stat(b)
	return err1 == nil && err2 == nil && x.Size() == y.Size()
}

func mirrorFiles(src, dst string, link bool, at time.Time) (int, error) {
	if err := os.MkdirAll(dst, 0o700); err != nil {
		return 0, err
	}
	present := map[string]bool{}
	n := 0
	err := filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) && p == src {
				return filepath.SkipDir
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(src, p)
		present[rel] = true
		n++
		to := filepath.Join(dst, rel)
		if sameSize(p, to) {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		_ = os.Remove(to)
		if link && os.Link(p, to) == nil {
			return nil
		}
		return copyFileAtomic(p, to)
	})
	if err != nil {
		return n, err
	}
	gone := map[string]string{}
	if raw, err := os.ReadFile(filepath.Join(dst, goneFile)); err == nil {
		_ = json.Unmarshal(raw, &gone)
	}
	_ = filepath.WalkDir(dst, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(dst, p)
		if rel == goneFile || strings.HasSuffix(rel, ".part") || present[rel] {
			if strings.HasSuffix(rel, ".part") {
				_ = os.Remove(p)
			}
			return nil
		}
		first, ok := gone[rel]
		if !ok {
			gone[rel] = at.UTC().Format(time.RFC3339)
			return nil
		}
		if t, err := time.Parse(time.RFC3339, first); err == nil && at.Sub(t) > filesKeepGone {
			_ = os.Remove(p)
			delete(gone, rel)
		}
		return nil
	})
	for rel := range gone {
		if present[rel] {
			delete(gone, rel)
		}
	}
	raw, _ := json.Marshal(gone)
	return n, os.WriteFile(filepath.Join(dst, goneFile), raw, 0o600)
}

func restoreFiles(mirror, dst string) (int, error) {
	n := 0
	err := filepath.WalkDir(mirror, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			if p == mirror {
				return filepath.SkipDir
			}
			return err
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel, _ := filepath.Rel(mirror, p)
		if rel == goneFile {
			return nil
		}
		to := filepath.Join(dst, rel)
		if _, err := os.Stat(to); err == nil {
			return nil
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if os.Link(p, to) != nil {
			if err := copyFileAtomic(p, to); err != nil {
				return err
			}
		}
		n++
		return nil
	})
	return n, err
}

func (b *Backups) backupFiles(at time.Time) error {
	_, err := mirrorFiles(b.attachDir(), b.filesDir(), true, at)
	return err
}

func validCopyDir(dir, dataDir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", nil
	}
	dir = filepath.Clean(expandHome(dir))
	if !filepath.IsAbs(dir) {
		return "", invalid("choose a full folder path")
	}
	fi, err := os.Stat(dir)
	if err != nil || !fi.IsDir() {
		return "", invalid("that folder does not exist")
	}
	data := filepath.Clean(dataDir)
	if dir == data || strings.HasPrefix(dir+string(filepath.Separator), data+string(filepath.Separator)) {
		return "", invalid("choose a folder outside Khinetic's own data folder")
	}
	return dir, nil
}

func iCloudDir() string {
	dir := filepath.Join(homeDir(), "Library", "Mobile Documents", "com~apple~CloudDocs")
	if fi, err := os.Stat(dir); err == nil && fi.IsDir() {
		return dir
	}
	return ""
}

func (b *Backups) copyOut(at time.Time) {
	dest := b.settings().CopyTo
	if dest == "" {
		return
	}
	b.copyMu.Lock()
	defer b.copyMu.Unlock()
	err := b.copyOutTo(dest, at)
	b.mu.Lock()
	b.copy = CopyStatus{At: at.UTC().Format(time.RFC3339)}
	if err != nil {
		b.copy.Error = err.Error()
		log.Printf("backup copy: %v", err)
	}
	b.mu.Unlock()
}

func (b *Backups) copyOutTo(chosen string, at time.Time) error {
	if fi, err := os.Stat(chosen); err != nil || !fi.IsDir() {
		return fmt.Errorf("the folder %s is not available", chosen)
	}
	dest := filepath.Join(chosen, copyFolderName)
	if err := os.MkdirAll(dest, 0o700); err != nil {
		return err
	}
	local := b.list()
	have := map[string]bool{}
	for _, x := range local {
		have[x.Name] = true
		to := filepath.Join(dest, x.Name)
		if sameSize(filepath.Join(b.dir, x.Name), to) {
			continue
		}
		if err := copyFileAtomic(filepath.Join(b.dir, x.Name), to); err != nil {
			return fmt.Errorf("could not copy %s: %w", x.Name, err)
		}
	}
	ents, _ := os.ReadDir(dest)
	for _, e := range ents {
		if backupName.MatchString(e.Name()) && !have[e.Name()] {
			_ = os.Remove(filepath.Join(dest, e.Name()))
		}
	}
	if _, err := mirrorFiles(b.attachDir(), filepath.Join(dest, "files"), false, at); err != nil {
		return fmt.Errorf("could not copy attached files: %w", err)
	}
	return nil
}

func (a *App) backupSettingsRoutes(mux *http.ServeMux) {
	b := a.backups
	mux.HandleFunc("PUT /api/backups/settings", func(w http.ResponseWriter, r *http.Request) {
		var in BackupSettings
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		dir, err := validCopyDir(in.CopyTo, b.dataDir())
		if err != nil {
			fail(w, err)
			return
		}
		if err := b.saveSettings(BackupSettings{CopyTo: dir}); err != nil {
			fail(w, err)
			return
		}
		b.mu.Lock()
		b.copy = CopyStatus{}
		b.mu.Unlock()
		if dir != "" {
			go b.copyOut(time.Now())
		}
		writeJSON(w, map[string]string{"copy_to": dir})
	})
}
