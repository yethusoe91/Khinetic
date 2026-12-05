package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"
)

func newTestStore(t *testing.T) *Store {
	t.Helper()
	s, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.db.Close() })
	return s
}

func newTestApp(t *testing.T) *App {
	t.Helper()
	dir := t.TempDir()
	store := newTestStore(t)
	plugin := filepath.Join(dir, "plugin")
	skills := Skills{dir: filepath.Join(plugin, "skills"), trash: filepath.Join(dir, "trash", "skills")}
	if err := skills.Init(plugin); err != nil {
		t.Fatal(err)
	}
	a := &App{store: store, runner: NewRunner(store, "http://127.0.0.1:0", dir, plugin), skills: skills, events: NewHub(), backups: newBackups(dir, filepath.Join(dir, "k.db"))}
	a.backups.db = store.db
	a.runner.onFinish = a.runFinished
	a.runner.onIdle = a.runIdle
	store.onDone = a.cardDone
	store.onReady = a.startIfReady
	t.Cleanup(func() {
		a.runner.StopAll()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = a.runner.Wait(ctx)
	})
	return a
}

const testHost = "khinetic.localhost:7790"

func localRequest(method, target string, body io.Reader) *http.Request {
	req := httptest.NewRequest(method, target, body)
	req.Host = testHost
	return req
}

func mustProject(t *testing.T, s *Store, name string) Project {
	t.Helper()
	p, err := s.SaveProject(Project{Name: name})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func mustCard(t *testing.T, s *Store, pid int64, title, col string) Card {
	t.Helper()
	c, err := s.SaveCard(Card{ProjectID: pid, Title: title, Column: col})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

type resp struct {
	Code int
	Body []byte
}

func (r resp) json(t *testing.T, v any) {
	t.Helper()
	if err := json.Unmarshal(r.Body, v); err != nil {
		t.Fatalf("decode %q: %v", r.Body, err)
	}
}

func do(t *testing.T, h http.Handler, method, path string, body any, hdr ...string) resp {
	t.Helper()
	var rd io.Reader
	switch b := body.(type) {
	case nil:
	case string:
		rd = bytes.NewBufferString(b)
	case []byte:
		rd = bytes.NewReader(b)
	default:
		raw, err := json.Marshal(b)
		if err != nil {
			t.Fatal(err)
		}
		rd = bytes.NewReader(raw)
	}
	req := localRequest(method, path, rd)
	for i := 0; i+1 < len(hdr); i += 2 {
		if hdr[i] == "Host" {
			req.Host = hdr[i+1]
			continue
		}
		req.Header.Set(hdr[i], hdr[i+1])
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return resp{Code: rec.Code, Body: rec.Body.Bytes()}
}

func init() {
	lsregister = ""
}

func promptOf(t *testing.T, raw []byte) string {
	t.Helper()
	var line struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if len(raw) == 0 {
		return ""
	}
	if err := json.Unmarshal(raw, &line); err != nil {
		t.Fatalf("stdin is not a stream-json line: %q", raw)
	}
	return line.Message.Content
}
