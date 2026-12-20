package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	backupKeepDaily  = 7
	backupKeepWeekly = 4
	backupKeepManual = 10
	backupKeepSafety = 3
	backupKeepUpdate = 3
	backupKeepRecent = 10
	backupRecent     = 24 * time.Hour
	backupEvery      = 24 * time.Hour
	backupCheckEvery = time.Hour
	backupStamp      = "2006-01-02T150405Z"
	restoreSuffix    = ".restore"
)

var backupName = regexp.MustCompile(`^khinetic-(\d{4}-\d{2}-\d{2}T\d{6}Z)-(auto|manual|safety|imported|upgrade)\.db$`)

type Backup struct {
	Name    string         `json:"name"`
	Kind    string         `json:"kind"`
	At      string         `json:"at"`
	Size    int64          `json:"size"`
	Summary *BackupSummary `json:"summary,omitempty"`
}

type Backups struct {
	dir    string
	dbPath string
	db     *sql.DB
	mu     sync.Mutex
	err    string
	copyMu sync.Mutex
	copy   CopyStatus
	sumMu  sync.Mutex
	sums   map[string]summaryEntry
}

func newBackups(dataDir, dbPath string) *Backups {
	return &Backups{dir: filepath.Join(dataDir, "backups"), dbPath: dbPath}
}

func openRaw(path string) (*sql.DB, error) {
	return sql.Open("sqlite", path+"?_pragma=busy_timeout(5000)")
}

func checkCopy(path string) error {
	db, err := openRaw(path)
	if err != nil {
		return err
	}
	defer db.Close()
	var res string
	if err := db.QueryRow(`PRAGMA integrity_check`).Scan(&res); err != nil {
		return err
	}
	if res != "ok" {
		return fmt.Errorf("integrity check: %s", res)
	}
	return nil
}

func (b *Backups) snapshot(kind string, at time.Time) (Backup, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return Backup{}, err
	}
	name := fmt.Sprintf("khinetic-%s-%s.db", at.UTC().Format(backupStamp), kind)
	dest := filepath.Join(b.dir, name)
	if _, err := os.Stat(dest); err == nil {
		return Backup{}, invalid("a backup was made this second; try again")
	}
	tmp := dest + ".part"
	_ = os.Remove(tmp)
	db := b.db
	if db == nil {
		if _, err := os.Stat(b.dbPath); err != nil {
			return Backup{}, err
		}
		raw, err := openRaw(b.dbPath)
		if err != nil {
			return Backup{}, err
		}
		defer raw.Close()
		db = raw
	}
	if _, err := db.Exec(`VACUUM INTO ?`, tmp); err != nil {
		_ = os.Remove(tmp)
		return Backup{}, b.fail(fmt.Errorf("could not copy the database: %w", err))
	}
	if err := checkCopy(tmp); err != nil {
		_ = os.Remove(tmp)
		return Backup{}, b.fail(fmt.Errorf("the copy failed its check, so it was not kept: %w", err))
	}
	_ = os.Chmod(tmp, 0o600)
	if err := os.Rename(tmp, dest); err != nil {
		return Backup{}, b.fail(err)
	}
	b.err = ""
	if err := b.backupFiles(at); err != nil {
		_ = b.fail(fmt.Errorf("the database was saved, but attached files were not: %w", err))
	}
	b.prune(at)
	go b.copyOut(at)
	fi, _ := os.Stat(dest)
	x := Backup{Name: name, Kind: kind, At: at.UTC().Format(time.RFC3339)}
	if fi != nil {
		x.Size = fi.Size()
	}
	return x, nil
}

func (b *Backups) fail(err error) error {
	b.err = err.Error()
	log.Printf("backup: %v", err)
	return err
}

func (b *Backups) list() []Backup {
	ents, _ := os.ReadDir(b.dir)
	out := []Backup{}
	for _, e := range ents {
		m := backupName.FindStringSubmatch(e.Name())
		if m == nil || e.IsDir() {
			continue
		}
		t, err := time.Parse(backupStamp, m[1])
		if err != nil {
			continue
		}
		x := Backup{Name: e.Name(), Kind: m[2], At: t.UTC().Format(time.RFC3339)}
		if fi, err := e.Info(); err == nil {
			x.Size = fi.Size()
		}
		out = append(out, x)
	}
	sortBackups(out)
	return out
}

func sortBackups(xs []Backup) {
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].At > xs[j].At })
}

func keepBackups(xs []Backup, loc *time.Location, now time.Time) map[string]bool {
	keep := map[string]bool{}
	days, weeks := map[string]bool{}, map[string]bool{}
	biggestOfDay := map[string]Backup{}
	var biggestSafety Backup
	counts := map[string]int{}
	recent := 0
	for _, x := range xs {
		switch x.Kind {
		case "manual", "safety", "imported", "upgrade":
			limit := backupKeepManual
			if x.Kind == "imported" {
				limit = backupKeepImport
			}
			if x.Kind == "upgrade" {
				limit = backupKeepUpdate
			}
			if x.Kind == "safety" {
				limit = backupKeepSafety
				if x.Size > biggestSafety.Size {
					biggestSafety = x
				}
			}
			if counts[x.Kind] < limit {
				keep[x.Name] = true
			}
			counts[x.Kind]++
			continue
		}
		t, _ := time.Parse(time.RFC3339, x.At)
		if now.Sub(t) < backupRecent && recent < backupKeepRecent {
			recent++
			keep[x.Name] = true
		}
		lt := t.In(loc)
		day := lt.Format("2006-01-02")
		y, w := lt.ISOWeek()
		week := fmt.Sprintf("%d-%02d", y, w)
		if !days[day] && len(days) < backupKeepDaily {
			days[day] = true
			keep[x.Name] = true
		}
		if days[day] && x.Size > biggestOfDay[day].Size {
			biggestOfDay[day] = x
		}
		if !weeks[week] && len(weeks) < backupKeepWeekly {
			weeks[week] = true
			keep[x.Name] = true
		}
	}
	for _, x := range biggestOfDay {
		keep[x.Name] = true
	}
	if biggestSafety.Name != "" {
		keep[biggestSafety.Name] = true
	}
	return keep
}

func (b *Backups) prune(at time.Time) {
	keep := keepBackups(b.list(), time.Local, at)
	for _, x := range b.list() {
		if !keep[x.Name] {
			_ = os.Remove(filepath.Join(b.dir, x.Name))
		}
	}
	ents, _ := os.ReadDir(b.dir)
	for _, e := range ents {
		if strings.HasSuffix(e.Name(), ".part") {
			_ = os.Remove(filepath.Join(b.dir, e.Name()))
		}
	}
}

func (b *Backups) newestAuto() time.Time {
	for _, x := range b.list() {
		if x.Kind == "auto" || x.Kind == "upgrade" {
			t, _ := time.Parse(time.RFC3339, x.At)
			return t
		}
	}
	return time.Time{}
}

func (b *Backups) pendingRestore() string {
	target, err := os.Readlink(b.dbPath + restoreSuffix)
	if err != nil {
		return ""
	}
	return filepath.Base(target)
}

func (b *Backups) applyPendingRestore() error {
	link := b.dbPath + restoreSuffix
	target, err := os.Readlink(link)
	if err != nil {
		return nil
	}
	_ = os.Remove(link)
	if !backupName.MatchString(filepath.Base(target)) || filepath.Dir(target) != b.dir {
		return fmt.Errorf("restore: ignoring unexpected file %s", target)
	}
	if err := checkCopy(target); err != nil {
		return fmt.Errorf("restore: %s failed its check: %w", filepath.Base(target), err)
	}
	if _, err := os.Stat(b.dbPath); err == nil {
		if _, err := b.snapshot("safety", time.Now()); err != nil {
			return fmt.Errorf("restore: could not save the current data first: %w", err)
		}
	}
	data, err := os.ReadFile(target)
	if err != nil {
		return err
	}
	tmp := b.dbPath + ".restoring"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	for _, f := range []string{b.dbPath + "-wal", b.dbPath + "-shm"} {
		_ = os.Remove(f)
	}
	if err := os.Rename(tmp, b.dbPath); err != nil {
		return err
	}
	log.Printf("restored the database from %s", filepath.Base(target))
	if n, err := restoreFiles(b.filesDir(), b.attachDir()); err != nil {
		log.Printf("restore: attached files: %v", err)
	} else if n > 0 {
		log.Printf("restore: put back %d attached files", n)
	}
	return nil
}

func (b *Backups) requestRestore(name string) error {
	if !backupName.MatchString(name) {
		return invalid("not a backup")
	}
	path := filepath.Join(b.dir, name)
	if _, err := os.Stat(path); err != nil {
		return ErrNotFound
	}
	if err := checkCopy(path); err != nil {
		return invalid("this backup failed its check and cannot be restored")
	}
	link := b.dbPath + restoreSuffix
	_ = os.Remove(link)
	return os.Symlink(path, link)
}

func (b *Backups) loop(stop <-chan struct{}) {
	t := time.NewTicker(backupCheckEvery)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
		}
		if time.Since(b.newestAuto()) >= backupEvery {
			_, _ = b.snapshot("auto", time.Now())
		}
	}
}

func (a *App) backupRoutes(mux *http.ServeMux) {
	b := a.backups
	mux.HandleFunc("GET /api/backups", func(w http.ResponseWriter, r *http.Request) {
		b.mu.Lock()
		lastErr := b.err
		b.mu.Unlock()
		b.mu.Lock()
		cs := b.copy
		b.mu.Unlock()
		writeJSON(w, map[string]any{"dir": b.dir, "items": b.listWithSummary(), "current": b.current(), "pending_restore": b.pendingRestore(), "error": lastErr,
			"copy_to": b.settings().CopyTo, "copy_folder": copyFolderName, "copy": cs, "icloud": iCloudDir(),
			"keep": map[string]int{"recent": backupKeepRecent, "daily": backupKeepDaily, "weekly": backupKeepWeekly, "manual": backupKeepManual, "update": backupKeepUpdate}})
	})
	mux.HandleFunc("POST /api/backups", func(w http.ResponseWriter, r *http.Request) {
		x, err := b.snapshot("manual", time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, x)
	})
	mux.HandleFunc("POST /api/backups/{name}/restore", func(w http.ResponseWriter, r *http.Request) {
		name := r.PathValue("name")
		if err := b.requestRestore(name); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]string{"pending_restore": name})
	})
	mux.HandleFunc("POST "+importRoute, a.importRoute)
	mux.HandleFunc("POST /api/backups/restart", func(w http.ResponseWriter, r *http.Request) {
		if b.pendingRestore() == "" {
			fail(w, invalid("no restore is waiting"))
			return
		}
		if !a.requestRestart() {
			fail(w, invalid("Khinetic cannot restart itself here; quit and reopen it"))
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE /api/backups/restore", func(w http.ResponseWriter, r *http.Request) {
		if err := os.Remove(b.dbPath + restoreSuffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/backups/reveal", func(w http.ResponseWriter, r *http.Request) {
		if runtime.GOOS != "darwin" {
			fail(w, invalid("only on macOS"))
			return
		}
		_ = os.MkdirAll(b.dir, 0o700)
		target := b.dir
		if xs := b.list(); len(xs) > 0 {
			target = filepath.Join(b.dir, xs[0].Name)
		}
		if err := exec.Command("open", "-R", target).Start(); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
}
