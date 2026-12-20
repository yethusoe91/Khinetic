package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestMigrateUndoesEverythingWhenOneStepFails(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	err = migrate(db, []string{`ALTER TABLE projects ADD COLUMN half_done TEXT`, `ALTER TABLE missing_table ADD COLUMN x TEXT`})
	if err == nil {
		t.Fatal("want an error from the broken step")
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('projects') WHERE name='half_done'`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("half-applied column left behind: %d %v", n, err)
	}
	if err := migrate(db, append([]string{`ALTER TABLE projects ADD COLUMN chrome INTEGER`}, migrations...)); err != nil {
		t.Fatalf("already applied steps must be skipped: %v", err)
	}
}

func TestNewVersionBacksUpBeforeOpeningTheData(t *testing.T) {
	dir := t.TempDir()
	kinds := func() map[string]int {
		out := map[string]int{}
		for _, x := range newBackups(dir, filepath.Join(dir, "khinetic.db")).list() {
			out[x.Kind]++
		}
		return out
	}
	start := func() {
		a, err := newApp(config{dataDir: dir, addr: "127.0.0.1:0"})
		if err != nil {
			t.Fatal(err)
		}
		a.store.db.Close()
	}
	start()
	if k := kinds(); len(k) != 0 {
		t.Fatalf("first run made backups: %v", k)
	}
	start()
	if k := kinds(); k["auto"] != 1 || k["upgrade"] != 0 {
		t.Fatalf("same version: %v", k)
	}
	if err := os.WriteFile(filepath.Join(dir, versionFile), []byte("v0.0.1"), 0o600); err != nil {
		t.Fatal(err)
	}
	start()
	if k := kinds(); k["upgrade"] != 1 {
		t.Fatalf("new version: %v", k)
	}
}

func TestUpgradeBackupsSurviveManyRestarts(t *testing.T) {
	at := time.Now()
	xs := []Backup{}
	for i := range 30 {
		xs = append(xs, Backup{Name: "auto" + string(rune('a'+i)), Kind: "auto", Size: 9, At: at.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339)})
	}
	xs = append(xs, Backup{Name: "before-update", Kind: "upgrade", Size: 1, At: at.Add(-time.Hour).Format(time.RFC3339)})
	if !keepBackups(xs, time.UTC, at)["before-update"] {
		t.Fatal("the copy made before the update was pruned")
	}
}

func TestWorkingAgentsUnknownIsAnError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "busy", http.StatusServiceUnavailable)
	}))
	addr := strings.TrimPrefix(srv.URL, "http://")
	if _, err := workingAgents(addr); err == nil {
		t.Fatal("a failing server must not count as idle")
	}
	srv.Close()
	if n, err := workingAgents(addr); err != nil || n != 0 {
		t.Fatalf("a stopped server has no agents: %d %v", n, err)
	}
}
