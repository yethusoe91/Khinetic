package main

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestKeepBackups(t *testing.T) {
	start := time.Date(2026, 12, 31, 12, 0, 0, 0, time.UTC)
	var xs []Backup
	for d := 0; d < 40; d++ {
		for h := 0; h < 2; h++ {
			at := start.AddDate(0, 0, -d).Add(-time.Duration(h) * time.Hour)
			xs = append(xs, Backup{Name: fmt.Sprintf("auto-%d-%d", d, h), Kind: "auto", At: at.Format(time.RFC3339)})
		}
	}
	for i := 0; i < 12; i++ {
		xs = append(xs, Backup{Name: fmt.Sprintf("manual-%d", i), Kind: "manual", At: start.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339)})
	}
	for i := 0; i < 5; i++ {
		xs = append(xs, Backup{Name: fmt.Sprintf("safety-%d", i), Kind: "safety", At: start.Add(-time.Duration(i) * time.Minute).Format(time.RFC3339)})
	}
	sortBackups(xs)
	keep := keepBackups(xs, time.UTC, start)
	if !keep["auto-0-1"] {
		t.Fatal("a copy from the last day was dropped")
	}
	for d := 0; d < 7; d++ {
		if !keep[fmt.Sprintf("auto-%d-0", d)] {
			t.Fatalf("newest backup of day %d dropped", d)
		}
		if d > 0 && keep[fmt.Sprintf("auto-%d-1", d)] {
			t.Fatalf("second backup of day %d kept", d)
		}
	}
	weeks := map[string]bool{}
	autos := 0
	for _, x := range xs {
		if keep[x.Name] && x.Kind == "auto" {
			autos++
			at, _ := time.Parse(time.RFC3339, x.At)
			y, w := at.ISOWeek()
			weeks[fmt.Sprintf("%d-%d", y, w)] = true
		}
	}
	if len(weeks) != 4 || autos > backupKeepDaily+backupKeepWeekly+1 {
		t.Fatalf("kept %d auto backups over %d weeks", autos, len(weeks))
	}
	if keep["auto-39-0"] {
		t.Fatal("oldest backup kept")
	}
	count := func(kind string) int {
		n := 0
		for _, x := range xs {
			if keep[x.Name] && x.Kind == kind {
				n++
			}
		}
		return n
	}
	if count("manual") != backupKeepManual || count("safety") != backupKeepSafety || !keep["manual-0"] || keep["manual-11"] {
		t.Fatalf("manual %d safety %d", count("manual"), count("safety"))
	}
}

func TestBackupAndRestore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "khinetic.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.SaveProject(Project{Name: "Before"}); err != nil {
		t.Fatal(err)
	}
	b := newBackups(dir, path)
	b.db = s.db
	x, err := b.snapshot("manual", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if err := checkCopy(filepath.Join(b.dir, x.Name)); err != nil {
		t.Fatal(err)
	}
	if fi, _ := os.Stat(filepath.Join(b.dir, x.Name)); fi.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %v", fi.Mode().Perm())
	}
	if _, err := s.SaveProject(Project{Name: "After"}); err != nil {
		t.Fatal(err)
	}

	for _, bad := range []string{"../khinetic.db", "khinetic.db", "khinetic-2026-01-01T000000Z-auto.db"} {
		if err := b.requestRestore(bad); err == nil {
			t.Fatalf("restore of %q accepted", bad)
		}
	}
	junk := "khinetic-2026-01-01T000000Z-manual.db"
	_ = os.WriteFile(filepath.Join(b.dir, junk), []byte("not a database"), 0o600)
	if err := b.requestRestore(junk); err == nil {
		t.Fatal("corrupt backup accepted")
	}
	if err := b.requestRestore(x.Name); err != nil {
		t.Fatal(err)
	}
	if b.pendingRestore() != x.Name {
		t.Fatalf("pending %q", b.pendingRestore())
	}
	s.db.Close()

	b2 := newBackups(dir, path)
	if err := b2.applyPendingRestore(); err != nil {
		t.Fatal(err)
	}
	if b2.pendingRestore() != "" {
		t.Fatal("restore still pending after start")
	}
	s2, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s2.db.Close()
	ps, _ := s2.Projects()
	names := map[string]bool{}
	for _, p := range ps {
		names[p.Name] = true
	}
	if !names["Before"] || names["After"] {
		t.Fatalf("restored projects %v", names)
	}
	var safety string
	for _, y := range b2.list() {
		if y.Kind == "safety" {
			safety = y.Name
		}
	}
	if safety == "" {
		t.Fatal("no safety copy of the data before restoring")
	}
	raw, _ := openRaw(filepath.Join(b2.dir, safety))
	defer raw.Close()
	var n int
	_ = raw.QueryRow(`SELECT COUNT(*) FROM projects WHERE name='After'`).Scan(&n)
	if n != 1 {
		t.Fatal("safety copy is missing the newer data")
	}
}

func TestBackupAPI(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	var x Backup
	do(t, h, "POST", "/api/backups", nil).json(t, &x)
	if x.Kind != "manual" || x.Size == 0 {
		t.Fatalf("backup %+v", x)
	}
	var got struct {
		Items []Backup `json:"items"`
	}
	do(t, h, "GET", "/api/backups", nil).json(t, &got)
	if len(got.Items) != 1 || got.Items[0].Name != x.Name {
		t.Fatalf("list %+v", got.Items)
	}
	if r := do(t, h, "POST", "/api/backups/khinetic.db/restore", nil); r.Code != http.StatusBadRequest {
		t.Fatalf("bad name %d", r.Code)
	}
}

func TestRestartToRestore(t *testing.T) {
	a := newTestApp(t)
	a.restart = make(chan struct{}, 1)
	h := a.routes()
	if r := do(t, h, "POST", "/api/backups/restart", nil); r.Code != http.StatusBadRequest {
		t.Fatalf("restart without a waiting restore: %d", r.Code)
	}
	var x Backup
	do(t, h, "POST", "/api/backups", nil).json(t, &x)
	if r := do(t, h, "POST", "/api/backups/"+x.Name+"/restore", nil); r.Code != http.StatusOK {
		t.Fatalf("request restore %d", r.Code)
	}
	if r := do(t, h, "POST", "/api/backups/restart", nil); r.Code != http.StatusOK {
		t.Fatalf("restart %d", r.Code)
	}
	select {
	case <-a.restart:
	default:
		t.Fatal("restart was not signalled")
	}
	if r := do(t, h, "POST", "/api/backups/restart", nil); r.Code != http.StatusOK {
		t.Fatalf("second restart %d", r.Code)
	}
	if r := do(t, h, "POST", "/api/backups/restart", nil); r.Code != http.StatusOK {
		t.Fatalf("restart must not block when one is already waiting: %d", r.Code)
	}
}

func TestRestartArgsDropOpen(t *testing.T) {
	got := restartArgs([]string{"khinetic", "-addr", "127.0.0.1:7790", "-open", "--open=true", "-parent", "12"})
	want := []string{"khinetic", "-addr", "127.0.0.1:7790", "-parent", "12"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("got %v", got)
	}
}

func TestKeepBackupsAfterDataLoss(t *testing.T) {
	now := time.Date(2026, 12, 10, 23, 0, 0, 0, time.UTC)
	var xs []Backup
	add := func(name, kind string, at time.Time, size int64) {
		xs = append(xs, Backup{Name: name, Kind: kind, At: at.Format(time.RFC3339), Size: size})
	}
	add("good-today", "auto", now.Add(-30*time.Minute), 900)
	for i := 0; i < 15; i++ {
		add(fmt.Sprintf("empty-today-%d", i), "auto", now.Add(-time.Duration(i)*time.Minute), 188)
	}
	add("good-yesterday", "auto", now.Add(-30*time.Hour), 800)
	add("empty-yesterday", "auto", now.Add(-26*time.Hour), 188)
	add("old-full-safety", "safety", now.AddDate(0, 0, -4), 640)
	for i := 0; i < 4; i++ {
		add(fmt.Sprintf("empty-safety-%d", i), "safety", now.Add(-time.Duration(i)*time.Minute), 188)
	}
	sortBackups(xs)
	keep := keepBackups(xs, time.UTC, now)
	for _, name := range []string{"good-today", "good-yesterday", "empty-yesterday", "old-full-safety", "empty-today-0"} {
		if !keep[name] {
			t.Errorf("%s was dropped", name)
		}
	}
	recent := 0
	for _, x := range xs {
		if keep[x.Name] && strings.HasPrefix(x.Name, "empty-today") {
			recent++
		}
	}
	if recent != backupKeepRecent {
		t.Errorf("kept %d recent copies, want %d", recent, backupKeepRecent)
	}
}
