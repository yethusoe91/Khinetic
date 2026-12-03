package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDesktopAppInstalled(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	old := desktopAppDirs
	desktopAppDirs = []string{dir}
	t.Cleanup(func() { desktopAppDirs = old })
	plist := filepath.Join(dir, "Khinetic.app", "Contents", "Info.plist")
	if err := os.MkdirAll(filepath.Dir(plist), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plist, []byte(appInfoPlist()), 0o644); err != nil {
		t.Fatal(err)
	}
	if desktopAppInstalled() {
		t.Fatal("the browser shortcut app was taken for the desktop app")
	}
	if err := os.WriteFile(plist, []byte("<key>CFBundleIdentifier</key><string>"+desktopBundleID+"</string>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if !desktopAppInstalled() {
		t.Fatal("the desktop app was not found")
	}
}
