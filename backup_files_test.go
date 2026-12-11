package main

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func writeAt(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackupAttachedFiles(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "khinetic.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	b := newBackups(dir, path)
	b.db = s.db
	keep := filepath.Join(b.attachDir(), "1", "2", "shot.png")
	gone := filepath.Join(b.attachDir(), "1", "2", "old.txt")
	writeAt(t, keep, "png bytes")
	writeAt(t, gone, "old")
	x, err := b.snapshot("manual", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	mk := filepath.Join(b.filesDir(), "1", "2", "shot.png")
	a, _ := os.Stat(keep)
	m, err := os.Stat(mk)
	if err != nil || !os.SameFile(a, m) {
		t.Fatalf("mirror should hard link the attachment: %v", err)
	}
	if st, ok := m.Sys().(*syscall.Stat_t); ok && st.Nlink < 2 {
		t.Fatal("expected a hard link")
	}

	_ = os.Remove(gone)
	_, _ = mirrorFiles(b.attachDir(), b.filesDir(), true, time.Now())
	mg := filepath.Join(b.filesDir(), "1", "2", "old.txt")
	if _, err := os.Stat(mg); err != nil {
		t.Fatal("a deleted attachment must stay in the mirror for a while")
	}
	_, _ = mirrorFiles(b.attachDir(), b.filesDir(), true, time.Now().Add(filesKeepGone+time.Hour))
	if _, err := os.Stat(mg); err == nil {
		t.Fatal("the mirror should drop files deleted long ago")
	}

	_ = os.RemoveAll(b.attachDir())
	if err := b.requestRestore(x.Name); err != nil {
		t.Fatal(err)
	}
	s.db.Close()
	if err := newBackups(dir, path).applyPendingRestore(); err != nil {
		t.Fatal(err)
	}
	if got, err := os.ReadFile(keep); err != nil || string(got) != "png bytes" {
		t.Fatalf("restore should put attached files back: %q %v", got, err)
	}
}

func TestBackupCopyOut(t *testing.T) {
	dir := t.TempDir()
	out := t.TempDir()
	path := filepath.Join(dir, "khinetic.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	b := newBackups(dir, path)
	b.db = s.db
	writeAt(t, filepath.Join(b.attachDir(), "1", "1", "a.txt"), "hello")

	for _, bad := range []string{"relative/dir", "/no/such/folder", dir, filepath.Join(dir, "backups")} {
		_ = os.MkdirAll(filepath.Join(dir, "backups"), 0o700)
		if _, err := validCopyDir(bad, dir); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	got, err := validCopyDir(out, dir)
	if err != nil || got != out {
		t.Fatalf("valid dir: %q %v", got, err)
	}
	if err := b.saveSettings(BackupSettings{CopyTo: out}); err != nil {
		t.Fatal(err)
	}
	stray := filepath.Join(out, "khinetic-2020-01-01T000000Z-auto.db")
	writeAt(t, stray, "someone else's file")
	x, err := b.snapshot("manual", time.Now())
	if err != nil {
		t.Fatal(err)
	}
	b.copyOut(time.Now())
	dest := filepath.Join(out, copyFolderName)
	if err := checkCopy(filepath.Join(dest, x.Name)); err != nil {
		t.Fatalf("copied backup: %v", err)
	}
	if got, err := os.ReadFile(filepath.Join(dest, "files", "1", "1", "a.txt")); err != nil || string(got) != "hello" {
		t.Fatalf("copied file %q %v", got, err)
	}
	if _, err := os.Stat(stray); err != nil {
		t.Fatal("files outside the Khinetic Backups folder must be left alone")
	}
	if cs := lockedCopyStatus(b); cs.Error != "" || cs.At == "" {
		t.Fatalf("copy status %+v", cs)
	}
	_ = os.RemoveAll(out)
	b.copyOut(time.Now())
	if lockedCopyStatus(b).Error == "" {
		t.Fatal("a missing folder should be reported")
	}
}

func lockedCopyStatus(b *Backups) CopyStatus {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.copy
}
