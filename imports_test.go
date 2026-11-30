package main

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeSkill(t *testing.T, root, name, desc string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "scripts"), 0o755); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(fmt.Sprintf("---\nname: %s\ndescription: %s\n---\n\nbody\n", name, desc)), 0o644)
	os.WriteFile(filepath.Join(dir, "scripts", "run.sh"), []byte("echo hi\n"), 0o755)
	return dir
}

func TestSkillImport(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	t.Setenv("HOME", t.TempDir())
	personal := filepath.Join(homeDir(), ".claude", "skills")
	writeSkill(t, personal, "smoke-test", "Run a smoke test")
	writeSkill(t, personal, "Bad_Name", "skipped")
	proj := t.TempDir()
	writeSkill(t, filepath.Join(proj, ".claude", "skills"), "release-check", "Check a release")
	outside := writeSkill(t, t.TempDir(), "evil", "not allowed")

	var got struct {
		Sources []SkillSource `json:"sources"`
		Skills  []ImportSkill `json:"skills"`
	}
	do(t, h, "GET", "/api/skills/importable?dir="+url.QueryEscape(proj), nil).json(t, &got)
	if len(got.Sources) != 2 || len(got.Skills) != 2 || got.Skills[0].Name != "release-check" || got.Skills[1].Installed {
		t.Fatalf("importable: %+v", got)
	}
	r := do(t, h, "POST", "/api/skills/import", map[string]any{"dir": proj, "paths": []string{got.Skills[0].Path, got.Skills[1].Path, outside}})
	if r.Code != 200 || !strings.Contains(string(r.Body), `"release-check","smoke-test"`) || !strings.Contains(string(r.Body), "not in a skills folder") {
		t.Fatalf("import: %d %s", r.Code, r.Body)
	}
	if _, err := os.Stat(filepath.Join(a.skills.dir, "smoke-test", "scripts", "run.sh")); err != nil {
		t.Fatalf("files not copied: %v", err)
	}
	sk, err := a.skills.Get("smoke-test")
	if err != nil || sk.Description != "Run a smoke test" {
		t.Fatalf("get: %+v %v", sk, err)
	}
	do(t, h, "GET", "/api/skills/importable", nil).json(t, &got)
	if len(got.Skills) != 1 || !got.Skills[0].Installed {
		t.Fatalf("installed flag: %+v", got.Skills)
	}
	if r := do(t, h, "POST", "/api/skills/import", map[string]any{"paths": []string{outside}}); r.Code != 400 {
		t.Fatalf("outside import: %d", r.Code)
	}
	if r := do(t, h, "POST", "/api/skills/import", map[string]any{"paths": []string{got.Skills[0].Path}}); r.Code != 200 {
		t.Fatalf("reimport: %d %s", r.Code, r.Body)
	}
}

func TestPickFolder(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	t.Setenv("HOME", t.TempDir())
	docs := filepath.Join(homeDir(), "Documents")
	os.MkdirAll(docs, 0o755)
	var gotStart, gotPrompt, answer string
	old := pickFolder
	t.Cleanup(func() { pickFolder = old })
	pickFolder = func(_ context.Context, start, prompt string) (string, error) {
		gotStart, gotPrompt = start, prompt
		return answer, nil
	}
	var got struct{ Path, Display string }
	answer = filepath.Join(docs, "shop") + "/"
	do(t, h, "POST", "/api/pick-folder", map[string]any{"start": "~/Documents/gone/deeper", "prompt": "Project folder"}).json(t, &got)
	if gotStart != docs || gotPrompt != "Project folder" || got.Path != filepath.Join(docs, "shop") || got.Display != "~/Documents/shop" {
		t.Fatalf("pick: start=%q prompt=%q got=%+v", gotStart, gotPrompt, got)
	}
	answer = ""
	do(t, h, "POST", "/api/pick-folder", map[string]any{"start": "relative"}).json(t, &got)
	if gotStart != homeDir() || gotPrompt != "Choose a folder" || got.Path != "" {
		t.Fatalf("cancel: start=%q got=%+v", gotStart, got)
	}
	pickFolder = func(context.Context, string, string) (string, error) { return "", errNoPicker }
	if r := do(t, h, "POST", "/api/pick-folder", map[string]any{}); r.Code != 501 {
		t.Fatalf("no picker: %d", r.Code)
	}
	pickMu.Lock()
	r := do(t, h, "POST", "/api/pick-folder", map[string]any{})
	pickMu.Unlock()
	if r.Code != 409 {
		t.Fatalf("second window: %d", r.Code)
	}
}
