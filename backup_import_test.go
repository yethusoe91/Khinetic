package main

import (
	"archive/zip"
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func backupBytes(t *testing.T, projects ...string) []byte {
	t.Helper()
	a := newTestApp(t)
	for _, p := range projects {
		mustProject(t, a.store, p)
	}
	var x Backup
	do(t, a.routes(), "POST", "/api/backups", nil).json(t, &x)
	raw, err := os.ReadFile(filepath.Join(a.backups.dir, x.Name))
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

type importResp struct {
	Backup Backup `json:"backup"`
	Files  int    `json:"files"`
}

func TestImportBackupDB(t *testing.T) {
	raw := backupBytes(t, "Shop", "Docs")
	a := newTestApp(t)
	h := a.routes()
	r := do(t, h, "POST", importRoute, raw)
	if r.Code != http.StatusOK {
		t.Fatalf("import %d %s", r.Code, r.Body)
	}
	var got importResp
	r.json(t, &got)
	if got.Backup.Kind != "imported" || got.Backup.Summary == nil {
		t.Fatalf("imported %+v", got.Backup)
	}
	if s := got.Backup.Summary; len(s.Projects) != 2 || s.Projects[0] != "Shop" || s.Projects[1] != "Docs" {
		t.Fatalf("summary %+v", s)
	}
	var list struct {
		Items   []Backup       `json:"items"`
		Current *BackupSummary `json:"current"`
	}
	do(t, h, "GET", "/api/backups", nil).json(t, &list)
	if len(list.Items) != 1 || list.Items[0].Summary == nil || list.Items[0].Summary.Projects[0] != "Shop" || list.Current == nil {
		t.Fatalf("list %+v current %+v", list.Items, list.Current)
	}
	if r := do(t, h, "POST", "/api/backups/"+got.Backup.Name+"/restore", nil); r.Code != http.StatusOK {
		t.Fatalf("imported copy cannot be restored: %d %s", r.Code, r.Body)
	}
}

func TestImportBackupZip(t *testing.T) {
	older := backupBytes(t, "Old")
	newer := backupBytes(t, "New")
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	put := func(name string, data []byte) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = w.Write(data)
	}
	put("backups/khinetic-2026-12-09T025147Z-auto.db", older)
	put("backups/khinetic-2026-12-10T153126Z-manual.db", newer)
	put("backups/files/1/report.txt", []byte("hello"))
	put("backups/files/.gone.json", []byte("{}"))
	put("backups/files/../../escape.txt", []byte("no"))
	put("__MACOSX/backups/._khinetic-2026-12-11T000000Z-manual.db", []byte("junk"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	a := newTestApp(t)
	r := do(t, a.routes(), "POST", importRoute, buf.Bytes())
	if r.Code != http.StatusOK {
		t.Fatalf("import %d %s", r.Code, r.Body)
	}
	var got importResp
	r.json(t, &got)
	if s := got.Backup.Summary; s == nil || len(s.Projects) != 1 || s.Projects[0] != "New" {
		t.Fatalf("picked the wrong copy: %+v", got.Backup.Summary)
	}
	if got.Files != 1 {
		t.Fatalf("files %d", got.Files)
	}
	if b, err := os.ReadFile(filepath.Join(a.backups.filesDir(), "1", "report.txt")); err != nil || string(b) != "hello" {
		t.Fatalf("attached file not imported: %v", err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(a.backups.dir), "escape.txt")); err == nil {
		t.Fatal("a zip entry escaped the backups folder")
	}
}

func TestImportRejectsOtherFiles(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	for _, body := range [][]byte{[]byte("hello, not a database"), append([]byte(sqliteMagic), make([]byte, 100)...)} {
		if r := do(t, h, "POST", importRoute, body); r.Code != http.StatusBadRequest {
			t.Fatalf("junk accepted: %d %s", r.Code, r.Body)
		}
	}
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("notes.txt")
	_, _ = w.Write([]byte("x"))
	_ = zw.Close()
	if r := do(t, h, "POST", importRoute, buf.Bytes()); r.Code != http.StatusBadRequest {
		t.Fatalf("zip without a backup accepted: %d", r.Code)
	}
	ents, _ := os.ReadDir(a.backups.dir)
	for _, e := range ents {
		if filepath.Ext(e.Name()) == ".part" || filepath.Ext(e.Name()) == ".db" {
			t.Fatalf("left behind %s", e.Name())
		}
	}
}
