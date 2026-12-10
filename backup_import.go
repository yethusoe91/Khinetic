package main

import (
	"archive/zip"
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const (
	maxImport         = 2 << 30
	backupKeepImport  = 5
	importRoute       = "/api/backups/import"
	sqliteMagic       = "SQLite format 3\x00"
	zipMagic          = "PK\x03\x04"
	importNotABackup  = "this file is not a Khinetic backup; choose a .db copy or a .zip of the backups folder"
	importNoDBInZip   = "the zip has no Khinetic backup in it"
	importReadFailure = "could not read the file"
)

type BackupSummary struct {
	Projects []string `json:"projects"`
	Chats    int      `json:"chats"`
	Messages int      `json:"messages"`
}

type summaryEntry struct {
	size int64
	mod  time.Time
	sum  BackupSummary
}

func summarizeDB(db *sql.DB) (BackupSummary, error) {
	s := BackupSummary{Projects: []string{}}
	rows, err := db.Query(`SELECT name FROM projects ORDER BY id`)
	if err != nil {
		return s, err
	}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return s, err
		}
		s.Projects = append(s.Projects, n)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return s, err
	}
	if err := db.QueryRow(`SELECT count(*) FROM sessions`).Scan(&s.Chats); err != nil {
		return s, err
	}
	if err := db.QueryRow(`SELECT count(*) FROM messages`).Scan(&s.Messages); err != nil {
		return s, err
	}
	return s, nil
}

func summarizeFile(p string) (BackupSummary, error) {
	db, err := sql.Open("sqlite", "file:"+p+"?mode=ro&_pragma=busy_timeout(5000)")
	if err != nil {
		return BackupSummary{}, err
	}
	defer db.Close()
	return summarizeDB(db)
}

func (b *Backups) summary(x Backup) (BackupSummary, bool) {
	p := filepath.Join(b.dir, x.Name)
	fi, err := os.Stat(p)
	if err != nil {
		return BackupSummary{}, false
	}
	b.sumMu.Lock()
	e, ok := b.sums[x.Name]
	b.sumMu.Unlock()
	if ok && e.size == fi.Size() && e.mod.Equal(fi.ModTime()) {
		return e.sum, true
	}
	s, err := summarizeFile(p)
	if err != nil {
		return BackupSummary{}, false
	}
	b.sumMu.Lock()
	if b.sums == nil {
		b.sums = map[string]summaryEntry{}
	}
	b.sums[x.Name] = summaryEntry{size: fi.Size(), mod: fi.ModTime(), sum: s}
	b.sumMu.Unlock()
	return s, true
}

func (b *Backups) listWithSummary() []Backup {
	xs := b.list()
	for i := range xs {
		if s, ok := b.summary(xs[i]); ok {
			xs[i].Summary = &s
		}
	}
	return xs
}

func (b *Backups) current() *BackupSummary {
	if b.db == nil {
		return nil
	}
	s, err := summarizeDB(b.db)
	if err != nil {
		return nil
	}
	return &s
}

func (b *Backups) importFile(r io.Reader, at time.Time) (Backup, int, error) {
	if err := os.MkdirAll(b.dir, 0o700); err != nil {
		return Backup{}, 0, err
	}
	upload := filepath.Join(b.dir, fmt.Sprintf("import-%d.part", at.UnixNano()))
	defer os.Remove(upload)
	f, err := os.OpenFile(upload, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return Backup{}, 0, err
	}
	_, err = io.Copy(f, r)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Backup{}, 0, err
	}
	head := make([]byte, 16)
	if h, err := os.Open(upload); err == nil {
		_, _ = io.ReadFull(h, head)
		h.Close()
	}
	dbFile, files := upload, 0
	switch {
	case bytes.HasPrefix(head, []byte(sqliteMagic)):
	case bytes.HasPrefix(head, []byte(zipMagic)):
		dbFile = upload + ".db.part"
		defer os.Remove(dbFile)
		if files, err = b.unzipBackup(upload, dbFile); err != nil {
			return Backup{}, 0, err
		}
	default:
		return Backup{}, 0, invalid(importNotABackup)
	}
	if err := checkCopy(dbFile); err != nil {
		return Backup{}, files, invalid(importNotABackup)
	}
	sum, err := summarizeFile(dbFile)
	if err != nil {
		return Backup{}, files, invalid(importNotABackup)
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	name := fmt.Sprintf("khinetic-%s-imported.db", at.UTC().Format(backupStamp))
	dest := filepath.Join(b.dir, name)
	if _, err := os.Stat(dest); err == nil {
		return Backup{}, files, invalid("a copy was added this second; try again")
	}
	if err := os.Rename(dbFile, dest); err != nil {
		return Backup{}, files, err
	}
	_ = os.Chmod(dest, 0o600)
	b.prune(at)
	x := Backup{Name: name, Kind: "imported", At: at.UTC().Format(time.RFC3339), Summary: &sum}
	if fi, err := os.Stat(dest); err == nil {
		x.Size = fi.Size()
	}
	return x, files, nil
}

func (b *Backups) unzipBackup(zipPath, dbOut string) (int, error) {
	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return 0, invalid(importNotABackup)
	}
	defer zr.Close()
	var pick *zip.File
	pickName := ""
	for _, f := range zr.File {
		if skipZipEntry(f) {
			continue
		}
		base := path.Base(f.Name)
		switch {
		case backupName.MatchString(base):
			if pickName == "" || pickName == "khinetic.db" || base > pickName {
				pick, pickName = f, base
			}
		case base == "khinetic.db" && pick == nil:
			pick, pickName = f, base
		}
	}
	if pick == nil {
		return 0, invalid(importNoDBInZip)
	}
	if err := extractZipFile(pick, dbOut); err != nil {
		return 0, err
	}
	n := 0
	for _, f := range zr.File {
		if skipZipEntry(f) {
			continue
		}
		rel, ok := zipFilesRel(f.Name)
		if !ok {
			continue
		}
		to := filepath.Join(b.filesDir(), rel)
		if _, err := os.Stat(to); err == nil {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return n, err
		}
		if err := extractZipFile(f, to); err != nil {
			return n, err
		}
		n++
	}
	return n, nil
}

func skipZipEntry(f *zip.File) bool {
	return f.FileInfo().IsDir() || strings.HasPrefix(f.Name, "__MACOSX/") || strings.Contains(f.Name, "/__MACOSX/") || strings.HasPrefix(path.Base(f.Name), "._")
}

func zipFilesRel(name string) (string, bool) {
	parts := strings.Split(name, "/")
	for i, p := range parts[:len(parts)-1] {
		files := p == "files" && (i == 0 || parts[i-1] == "backups")
		attach := p == "attachments" && i <= 1
		if !files && !attach {
			continue
		}
		rel := strings.Join(parts[i+1:], "/")
		if rel == "" || path.Base(rel) == goneFile || path.Base(rel) == ".DS_Store" || !filepath.IsLocal(rel) {
			return "", false
		}
		return filepath.FromSlash(rel), true
	}
	return "", false
}

func extractZipFile(f *zip.File, to string) error {
	rc, err := f.Open()
	if err != nil {
		return invalid(importReadFailure)
	}
	defer rc.Close()
	tmp := to + ".part"
	out, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	n, err := io.Copy(out, io.LimitReader(rc, maxImport+1))
	if cerr := out.Close(); err == nil {
		err = cerr
	}
	if err == nil && n > maxImport {
		err = invalid("the zip is too large")
	}
	if err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, to)
}

func (a *App) importRoute(w http.ResponseWriter, r *http.Request) {
	x, files, err := a.backups.importFile(r.Body, time.Now())
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		badBody(w, err, "")
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"backup": x, "files": files})
}
