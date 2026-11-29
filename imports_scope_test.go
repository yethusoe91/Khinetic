package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestProjectSkills(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	t.Setenv("HOME", t.TempDir())
	p := mustProject(t, a.store, "Shop")
	q := mustProject(t, a.store, "Other")

	plugin := t.TempDir()
	os.MkdirAll(filepath.Join(plugin, ".claude-plugin"), 0o755)
	os.WriteFile(filepath.Join(plugin, ".claude-plugin", "plugin.json"), []byte(`{"name":"shop"}`), 0o644)
	os.WriteFile(filepath.Join(plugin, ".DS_Store"), nil, 0o644)
	writeSkill(t, filepath.Join(plugin, "skills"), "shop-setup", "Set up the shop checkout")

	base := fmt.Sprintf("/api/projects/%d/skills", p.ID)
	var got struct {
		Sources []SkillSource `json:"sources"`
		Skills  []ImportSkill `json:"skills"`
	}
	do(t, h, "GET", base+"/importable?src="+url.QueryEscape(plugin), nil).json(t, &got)
	if len(got.Skills) != 1 || got.Skills[0].Name != "shop-setup" || got.Skills[0].Source != filepath.Join(plugin, "skills") {
		t.Fatalf("plugin source: %+v", got)
	}
	single := filepath.Join(plugin, "skills", "shop-setup")
	do(t, h, "GET", base+"/importable?src="+url.QueryEscape(single), nil).json(t, &got)
	if len(got.Skills) != 1 {
		t.Fatalf("single skill source: %+v", got)
	}
	if r := do(t, h, "POST", base+"/import", map[string]any{"src": plugin, "paths": []string{single}}); r.Code != 200 {
		t.Fatalf("import: %d %s", r.Code, r.Body)
	}

	var list struct {
		Skills []Skill `json:"skills"`
	}
	do(t, h, "GET", base, nil).json(t, &list)
	if len(list.Skills) != 1 || list.Skills[0].Name != "shop-setup" {
		t.Fatalf("project list: %+v", list)
	}
	do(t, h, "GET", "/api/skills", nil).json(t, &list)
	for _, s := range list.Skills {
		if s.Name == "shop-setup" {
			t.Fatal("project skill leaked into shared skills")
		}
	}
	list.Skills = nil
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/skills", q.ID), nil).json(t, &list)
	if len(list.Skills) != 0 {
		t.Fatalf("project skill leaked into other project: %+v", list)
	}
	manifest, err := os.ReadFile(filepath.Join(projectPluginDir(a.runner.dataDir, p.ID), ".claude-plugin", "plugin.json"))
	if err != nil || !strings.Contains(string(manifest), fmt.Sprintf("khinetic-project-%d", p.ID)) {
		t.Fatalf("manifest: %s %v", manifest, err)
	}
	if r := do(t, h, "PUT", base+"/qa-notes", map[string]string{"description": "QA notes for the shop", "body": "x"}); r.Code != 200 {
		t.Fatalf("put: %d %s", r.Code, r.Body)
	}
	if r := do(t, h, "GET", "/api/projects/999/skills", nil); r.Code != 404 {
		t.Fatalf("missing project: %d", r.Code)
	}
	if r := do(t, h, "DELETE", fmt.Sprintf("/api/projects/%d", p.ID), nil); r.Code != 200 {
		t.Fatalf("delete project: %d", r.Code)
	}
	if _, err := os.Stat(projectPluginDir(a.runner.dataDir, p.ID)); !os.IsNotExist(err) {
		t.Fatalf("project files not moved to trash: %v", err)
	}
}
