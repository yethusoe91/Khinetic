package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDataLockOneServer(t *testing.T) {
	dir := t.TempDir()
	a, err := lockData(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.publish("http://khinetic.localhost:7790"); err != nil {
		t.Fatal(err)
	}
	_, err = lockData(dir)
	if !errors.Is(err, errAlreadyRunning) || !strings.Contains(err.Error(), "http://khinetic.localhost:7790") {
		t.Fatalf("second lock: %v", err)
	}
	a.release()
	if _, err := os.Stat(urlFile(dir)); !os.IsNotExist(err) {
		t.Fatalf("url file left: %v", err)
	}
	b, err := lockData(dir)
	if err != nil {
		t.Fatalf("relock: %v", err)
	}
	b.release()
}

func TestWatchParentStopsWhenParentDiffers(t *testing.T) {
	done := make(chan struct{})
	go watchParent(context.Background(), os.Getppid()+1, 10*time.Millisecond, func() { close(done) })
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("watchParent did not notice the parent was gone")
	}
}

func TestWatchParentKeepsRunningWithParent(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 80*time.Millisecond)
	defer cancel()
	gone := false
	watchParent(ctx, os.Getppid(), 10*time.Millisecond, func() { gone = true })
	if gone {
		t.Fatal("watchParent stopped while the parent was alive")
	}
}

func TestTrimLog(t *testing.T) {
	path := filepath.Join(t.TempDir(), "khinetic.log")
	if err := os.WriteFile(path, make([]byte, 100), 0o600); err != nil {
		t.Fatal(err)
	}
	trimLog(path, 200)
	if st, _ := os.Stat(path); st.Size() != 100 {
		t.Fatalf("small log trimmed: %d", st.Size())
	}
	trimLog(path, 50)
	if st, _ := os.Stat(path); st.Size() != 0 {
		t.Fatalf("big log kept: %d", st.Size())
	}
}
