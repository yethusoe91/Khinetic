package main

import (
	"errors"
	"os"
	"strings"
	"testing"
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
