package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArtifactStore(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	x, err := s.SaveArtifact(Artifact{ProjectID: p.ID, Title: " Plan ", Content: "# hi"})
	if err != nil || x.Kind != "markdown" || x.Title != "Plan" || x.Size != 4 {
		t.Fatalf("save: %+v %v", x, err)
	}
	if _, err := s.SaveArtifact(Artifact{ProjectID: p.ID, Title: "x", Kind: "exe"}); err == nil {
		t.Fatal("bad kind accepted")
	}
	if _, err := s.SaveArtifact(Artifact{ProjectID: p.ID, Title: ""}); err == nil {
		t.Fatal("empty title accepted")
	}
	if _, err := s.SaveArtifact(Artifact{ProjectID: p.ID, Title: "big", Content: strings.Repeat("a", maxArtifact+1)}); err == nil {
		t.Fatal("oversize accepted")
	}
	other := mustProject(t, s, "Q")
	if _, err := s.SaveArtifact(Artifact{ID: x.ID, ProjectID: other.ID, Title: "steal"}); err != ErrNotFound {
		t.Fatalf("cross-project update: %v", err)
	}
	x.Kind, x.Content = "html", "<p>v2</p>"
	if x, err = s.SaveArtifact(x); err != nil || x.Content != "<p>v2</p>" {
		t.Fatalf("update: %+v %v", x, err)
	}
	list, _ := s.Artifacts(p.ID)
	if len(list) != 1 || list[0].Content != "" || list[0].Size != 9 {
		t.Fatalf("list: %+v", list)
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Artifact(x.ID); err != ErrNotFound {
		t.Fatalf("cascade: %v", err)
	}
}

func TestArtifactMCPAndAPI(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	q := mustProject(t, a.store, "Q")
	text, isErr := call(t, h, p.ID, "artifact_save", map[string]any{"title": "Report", "kind": "html", "content": "<script>fetch('/api/projects')</script><h1>ok</h1>"})
	if isErr || !strings.Contains(text, "Saved artifact #1") {
		t.Fatalf("save: %s", text)
	}
	if text, _ := call(t, h, p.ID, "artifact_list", nil); !strings.Contains(text, "#1 Report (html") {
		t.Fatalf("list: %s", text)
	}
	if text, _ := call(t, h, p.ID, "artifact_read", map[string]any{"id": 1}); !strings.Contains(text, "<h1>ok</h1>") {
		t.Fatalf("read: %s", text)
	}
	if _, isErr := call(t, h, q.ID, "artifact_read", map[string]any{"id": 1}); !isErr {
		t.Fatal("read from other project allowed")
	}
	if _, isErr := call(t, h, q.ID, "artifact_save", map[string]any{"id": 1, "title": "x", "content": "y"}); !isErr {
		t.Fatal("update from other project allowed")
	}

	var list []Artifact
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/artifacts", p.ID), nil).json(t, &list)
	if len(list) != 1 || list[0].Title != "Report" {
		t.Fatalf("api list: %+v", list)
	}
	r := do(t, h, "GET", "/api/artifacts/1/raw", nil)
	if r.Code != 200 || !strings.Contains(string(r.Body), "<h1>ok</h1>") {
		t.Fatalf("raw: %d %s", r.Code, r.Body)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, localRequest("GET", "/api/artifacts/1/raw", nil))
	csp := rec.Header().Get("Content-Security-Policy")
	if !strings.HasPrefix(csp, "sandbox allow-scripts") || strings.Contains(csp, "allow-same-origin") || !strings.Contains(csp, "default-src 'none'") {
		t.Fatalf("raw csp: %q", csp)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/html") {
		t.Fatalf("raw type: %q", ct)
	}
	if r := do(t, h, "GET", fmt.Sprintf("/api/projects/%d", p.ID), nil, "Origin", "null"); r.Code != http.StatusForbidden {
		t.Fatalf("sandboxed origin got %d", r.Code)
	}
	if r := do(t, h, "PATCH", "/api/artifacts/1", map[string]string{"title": "Final"}); r.Code != 200 || !strings.Contains(string(r.Body), "Final") || strings.Contains(string(r.Body), "<h1>") {
		t.Fatalf("rename: %d %s", r.Code, r.Body)
	}
	if r := do(t, h, "PATCH", "/api/artifacts/1", map[string]string{"title": " "}); r.Code != 400 {
		t.Fatalf("blank rename: %d", r.Code)
	}
	if r := do(t, h, "DELETE", "/api/artifacts/1", nil); r.Code != 200 {
		t.Fatalf("delete: %d", r.Code)
	}
	if r := do(t, h, "GET", "/api/artifacts/1/raw", nil); r.Code != 404 {
		t.Fatalf("after delete: %d", r.Code)
	}
}

func TestArtifactKeepsChat(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	first, _ := s.CreateSession(p.ID, "Plan chat", "qa", nil)
	second, _ := s.CreateSession(p.ID, "Other", "qa", nil)
	x, err := s.SaveArtifact(Artifact{ProjectID: p.ID, Title: "Plan", SessionID: &first.ID})
	if err != nil {
		t.Fatal(err)
	}
	x.SessionID = &second.ID
	if _, err := s.SaveArtifact(x); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Artifact(x.ID)
	if got.SessionID == nil || *got.SessionID != first.ID || got.SessionTitle != "Plan chat" {
		t.Fatalf("chat link: %+v", got)
	}
	if list, _ := s.Artifacts(p.ID); list[0].SessionID == nil || *list[0].SessionID != first.ID {
		t.Fatalf("list chat link: %+v", list)
	}
	if err := s.DeleteSession(first.ID); err != nil {
		t.Fatal(err)
	}
	if got, err = s.Artifact(x.ID); err != nil || got.SessionID != nil || got.SessionTitle != "" {
		t.Fatalf("after chat delete: %+v %v", got, err)
	}
}
