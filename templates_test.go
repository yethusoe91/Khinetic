package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"testing"
)

func TestTemplateFields(t *testing.T) {
	got := templateFields("Test {{ feature }} on {{url}}", "{{feature}} again, {{browser or device}}, {{}}, {{a{b}}")
	if !slices.Equal(got, []string{"feature", "url", "browser or device"}) {
		t.Fatalf("fields: %q", got)
	}
}

func TestStarterTemplatesSeedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	ts, _ := s.AllTemplates()
	if len(ts) != len(starterTemplates) {
		t.Fatalf("seeded %d", len(ts))
	}
	s.DeleteTemplate(ts[0].ID)
	s.db.Close()
	s, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if again, _ := s.AllTemplates(); len(again) != len(starterTemplates)-1 {
		t.Fatalf("deleted starter came back: %d", len(again))
	}
}

func TestTemplatesAPI(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	shop := mustProject(t, a.store, "Shop")
	blog := mustProject(t, a.store, "Blog")
	starters := len(starterTemplates)

	var card Template
	r := do(t, h, "POST", "/api/templates", map[string]any{"kind": "card", "name": "Smoke test", "title": "Smoke: {{area}}", "body": "Check {{area}} on {{env}}", "card_kind": "bug", "priority": "high", "agent": "qa", "project_id": shop.ID})
	r.json(t, &card)
	if r.Code != 200 || card.ProjectID == nil || *card.ProjectID != shop.ID || !slices.Equal(card.Fields, []string{"area", "env"}) || card.Agent != "qa" {
		t.Fatalf("create: %d %s", r.Code, r.Body)
	}
	var prompt Template
	do(t, h, "POST", "/api/templates", map[string]any{"kind": "prompt", "name": "Ask", "title": "ignored", "body": "Look at {{url}}", "agent": "qa"}).json(t, &prompt)
	if prompt.Title != "" || prompt.Agent != "" || prompt.ProjectID != nil {
		t.Fatalf("prompt kept card fields: %+v", prompt)
	}

	var list []Template
	do(t, h, "GET", fmt.Sprintf("/api/templates?project=%d", shop.ID), nil).json(t, &list)
	if len(list) != starters+2 {
		t.Fatalf("shop sees %d", len(list))
	}
	list = nil
	do(t, h, "GET", fmt.Sprintf("/api/templates?project=%d", blog.ID), nil).json(t, &list)
	if len(list) != starters+1 {
		t.Fatalf("blog sees shop's template: %d", len(list))
	}
	list = nil
	do(t, h, "GET", "/api/templates", nil).json(t, &list)
	if len(list) != starters+2 {
		t.Fatalf("all: %d", len(list))
	}

	var moved Template
	do(t, h, "PUT", fmt.Sprintf("/api/templates/%d", card.ID), map[string]any{"kind": "card", "name": "Smoke test", "title": "Smoke: {{area}}", "body": "x", "project_id": nil}).json(t, &moved)
	if moved.ProjectID != nil || moved.CardKind != "task" {
		t.Fatalf("share with all projects: %+v", moved)
	}

	for name, body := range map[string]map[string]any{
		"no kind":       {"name": "x", "body": "y"},
		"no name":       {"kind": "prompt", "body": "y"},
		"card no title": {"kind": "card", "name": "x"},
		"empty prompt":  {"kind": "prompt", "name": "x", "body": "  "},
		"bad agent":     {"kind": "card", "name": "x", "title": "t", "agent": "lead"},
		"bad priority":  {"kind": "card", "name": "x", "title": "t", "priority": "meh"},
	} {
		if r := do(t, h, "POST", "/api/templates", body); r.Code != 400 {
			t.Fatalf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	if r := do(t, h, "POST", "/api/templates", map[string]any{"kind": "prompt", "name": "x", "body": "y", "project_id": 999}); r.Code != 404 {
		t.Fatalf("missing project: %d", r.Code)
	}
	if r := do(t, h, "PUT", "/api/templates/999", map[string]any{"kind": "prompt", "name": "x", "body": "y"}); r.Code != 404 {
		t.Fatalf("missing template: %d", r.Code)
	}
	if r := do(t, h, "GET", "/api/templates?project=x", nil); r.Code != 400 {
		t.Fatalf("bad project: %d", r.Code)
	}

	scoped := mustTemplate(t, a.store, Template{Kind: "prompt", Name: "blog only", Body: "b", ProjectID: &blog.ID})
	do(t, h, "DELETE", fmt.Sprintf("/api/projects/%d", blog.ID), nil)
	if _, err := a.store.Template(scoped.ID); err != ErrNotFound {
		t.Fatalf("project template kept after project delete: %v", err)
	}
	if r := do(t, h, "DELETE", fmt.Sprintf("/api/templates/%d", prompt.ID), nil); r.Code != 200 {
		t.Fatalf("delete: %d", r.Code)
	}
	if r := do(t, h, "DELETE", fmt.Sprintf("/api/templates/%d", prompt.ID), nil); r.Code != 404 {
		t.Fatalf("delete again: %d", r.Code)
	}
}

func mustTemplate(t *testing.T, s *Store, x Template) Template {
	t.Helper()
	got, err := s.SaveTemplate(x)
	if err != nil {
		t.Fatal(err)
	}
	return got
}
