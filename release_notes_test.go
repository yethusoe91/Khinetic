package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestReleaseNotesNeedTheirOwnSection(t *testing.T) {
	log := filepath.Join(t.TempDir(), "CHANGELOG.md")
	if err := os.WriteFile(log, []byte("# Changelog\n\n## Next\n\n- Later\n\n## v1.2.0\n\n- One\n- Two\n\n## v1.1.0\n\n## v1.0.0\n\n- Old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	notes := func(version string) (string, error) {
		out, err := exec.Command("sh", "scripts/release-notes.sh", version, log).Output()
		return string(out), err
	}
	if got, err := notes("v1.2.0"); err != nil || got != "- One\n- Two\n" {
		t.Fatalf("v1.2.0: %q %v", got, err)
	}
	if got, err := notes("v1.0.0"); err != nil || got != "- Old\n" {
		t.Fatalf("v1.0.0: %q %v", got, err)
	}
	for _, v := range []string{"v1.1.0", "v1.2", "v9.0.0"} {
		if got, err := notes(v); err == nil {
			t.Fatalf("%s passed with %q", v, got)
		}
	}
}
