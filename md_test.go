package main

import (
	"bytes"
	"io/fs"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

func TestMarkdownRendererIsXSSSafe(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	out, err := exec.Command(node, "testdata/md_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("md.js XSS checks failed:\n%s", out)
	}
	t.Log(strings.TrimSpace(string(out)))
}

func TestMarkdownCopyConverters(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node not installed")
	}
	out, err := exec.Command(node, "testdata/md_copy_test.mjs").CombinedOutput()
	if err != nil {
		t.Fatalf("copy converter checks failed:\n%s", out)
	}
	t.Log(strings.TrimSpace(string(out)))
}

func TestWebHasNoExternalResources(t *testing.T) {
	external := regexp.MustCompile(`(?i)(src|href)\s*=\s*["']?(https?:)?//|@import|url\(\s*["']?(https?:)?//|fetch\(\s*["'](https?:)?//|new EventSource\(\s*["'](https?:)?//`)
	err := fs.WalkDir(webFS, "web", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		raw, err := webFS.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasPrefix(path, "web/vendor/") {
			raw = bytes.ReplaceAll(raw, []byte(`="@import"`), nil)
		}
		if m := external.Find(raw); m != nil {
			t.Errorf("%s loads an external resource: %s", path, m)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
