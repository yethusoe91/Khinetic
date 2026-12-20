package main

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestProjectDefaultAgent(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()

	var p Project
	do(t, h, "POST", "/api/projects", map[string]any{"name": "Shop", "default_agent": "qapm"}).json(t, &p)
	if p.DefaultAgent != "qapm" {
		t.Fatalf("default agent not saved on create: %+v", p)
	}
	if got, _ := a.store.Project(p.ID); got.DefaultAgent != "qapm" {
		t.Fatalf("default agent not stored: %+v", got)
	}

	r := do(t, h, "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "Shop", "default_agent": "boss"})
	if r.Code != http.StatusBadRequest {
		t.Fatalf("unknown agent accepted: %d %s", r.Code, r.Body)
	}

	do(t, h, "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "Shop", "default_agent": ""}).json(t, &p)
	if p.DefaultAgent != "" {
		t.Fatalf("default agent not cleared: %+v", p)
	}
}

func TestQAPMPersona(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")

	var s Session
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/sessions", p.ID), map[string]any{"agent": "qapm"}).json(t, &s)
	if s.Agent != "qapm" {
		t.Fatalf("session agent: %q", s.Agent)
	}
	prompt := a.runner.systemPrompt(p, s)
	for _, want := range []string{"user stories", "test cases", "acceptance criterion"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("qapm prompt missing %q", want)
		}
	}
	if !slices.Contains(runAgents, "qapm") {
		t.Fatal("qapm cannot run cards")
	}
	if Personas[len(Personas)-1].Key != "helper" {
		t.Fatal("helper must stay the fallback persona")
	}
}

func TestDevPersona(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "Shop")

	var s Session
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/sessions", p.ID), map[string]any{"agent": "dev"}).json(t, &s)
	if s.Agent != "dev" {
		t.Fatalf("session agent: %q", s.Agent)
	}
	prompt := a.runner.systemPrompt(p, s)
	for _, want := range []string{"new branch", "tests", "Never push", "Co-Authored-By", "move it to qa"} {
		if !strings.Contains(prompt, want) {
			t.Fatalf("dev prompt missing %q", want)
		}
	}
	if !slices.Contains(runAgents, "dev") {
		t.Fatal("dev cannot run cards")
	}
	lead := agentPrompt(p, "lead", "", "")
	if !strings.Contains(lead, `"dev" for code changes`) {
		t.Fatal("lead does not know when to pick dev")
	}
}
