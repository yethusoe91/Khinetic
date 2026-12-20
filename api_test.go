package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAPIProjectsAndCards(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()

	r := do(t, h, "POST", "/api/projects", map[string]any{"name": "  Shop  ", "emoji": "🛒"})
	if r.Code != http.StatusOK {
		t.Fatalf("create project: %d %s", r.Code, r.Body)
	}
	var p Project
	r.json(t, &p)
	if p.Name != "Shop" || p.ID == 0 {
		t.Fatalf("project: %+v", p)
	}
	r = do(t, h, "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "Shop 2", "dir": t.TempDir(), "chrome": true})
	if r.Code != http.StatusOK {
		t.Fatalf("update project: %d %s", r.Code, r.Body)
	}

	r = do(t, h, "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "Checkout", "kind": "story", "priority": "high"})
	if r.Code != http.StatusOK {
		t.Fatalf("create card: %d %s", r.Code, r.Body)
	}
	var c Card
	r.json(t, &c)
	if c.Column != "todo" || c.Kind != "story" {
		t.Fatalf("card: %+v", c)
	}
	r = do(t, h, "PUT", fmt.Sprintf("/api/cards/%d", c.ID), map[string]any{"title": "Checkout v2", "kind": "bug", "priority": "urgent", "column": "done"})
	if r.Code != http.StatusOK {
		t.Fatalf("update card: %d %s", r.Code, r.Body)
	}
	r.json(t, &c)
	if c.Title != "Checkout v2" || c.Column != "todo" {
		t.Fatalf("PUT must not move the card: %+v", c)
	}
	r = do(t, h, "POST", fmt.Sprintf("/api/cards/%d/move", c.ID), map[string]any{"column": "qa", "position": 0})
	if r.Code != http.StatusOK {
		t.Fatalf("move: %d %s", r.Code, r.Body)
	}
	r = do(t, h, "GET", fmt.Sprintf("/api/projects/%d/cards", p.ID), nil)
	var cs []Card
	r.json(t, &cs)
	if len(cs) != 1 || cs[0].Column != "qa" {
		t.Fatalf("cards: %+v", cs)
	}

	r = do(t, h, "POST", fmt.Sprintf("/api/projects/%d/memories", p.ID), map[string]any{"content": "fact", "global": true})
	if r.Code != http.StatusOK {
		t.Fatalf("memory: %d %s", r.Code, r.Body)
	}
	r = do(t, h, "POST", fmt.Sprintf("/api/projects/%d/sessions", p.ID), map[string]any{"agent": "qa"})
	var s Session
	r.json(t, &s)
	if s.Agent != "qa" || s.Title != "New chat" {
		t.Fatalf("session: %+v", s)
	}
	r = do(t, h, "PATCH", fmt.Sprintf("/api/sessions/%d", s.ID), map[string]any{"title": "Renamed"})
	if r.Code != http.StatusOK {
		t.Fatalf("rename: %d", r.Code)
	}
	r = do(t, h, "GET", fmt.Sprintf("/api/sessions/%d/messages", s.ID), nil)
	if r.Code != http.StatusOK || !strings.Contains(string(r.Body), `"running":false`) {
		t.Fatalf("messages: %d %s", r.Code, r.Body)
	}
	if r = do(t, h, "DELETE", fmt.Sprintf("/api/sessions/%d", s.ID), nil); r.Code != http.StatusOK {
		t.Fatalf("delete session: %d", r.Code)
	}
	if r = do(t, h, "DELETE", fmt.Sprintf("/api/cards/%d", c.ID), nil); r.Code != http.StatusOK {
		t.Fatalf("delete card: %d", r.Code)
	}

	r = do(t, h, "GET", "/api/meta", nil)
	if !strings.Contains(string(r.Body), `"kinds":["task","story","bug"]`) {
		t.Fatalf("meta: %s", r.Body)
	}
	r = do(t, h, "GET", "/api/floor", nil)
	if r.Code != http.StatusOK || !strings.Contains(string(r.Body), "Shop 2") {
		t.Fatalf("floor: %d %s", r.Code, r.Body)
	}
	if r = do(t, h, "DELETE", fmt.Sprintf("/api/projects/%d", p.ID), nil); r.Code != http.StatusOK {
		t.Fatalf("delete project: %d", r.Code)
	}
}

func TestAPIErrors(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	c := mustCard(t, a.store, p.ID, "card", "")
	sess, err := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	big := `{"title":"` + strings.Repeat("x", maxBody) + `"}`

	tests := []struct {
		name   string
		method string
		path   string
		body   any
		want   int
		hdr    []string
	}{
		{"missing card update", "PUT", "/api/cards/999", map[string]any{"title": "x"}, 404, nil},
		{"missing card move", "POST", "/api/cards/999/move", map[string]any{"column": "qa"}, 404, nil},
		{"missing card delete", "DELETE", "/api/cards/999", nil, 404, nil},
		{"missing card run", "POST", "/api/cards/999/run", nil, 404, nil},
		{"missing project update", "PUT", "/api/projects/999", map[string]any{"name": "x"}, 404, nil},
		{"missing project card", "POST", "/api/projects/999/cards", map[string]any{"title": "x"}, 404, nil},
		{"missing project session", "POST", "/api/projects/999/sessions", nil, 404, nil},
		{"missing session chat", "POST", "/api/sessions/999/messages", map[string]any{"text": "hi"}, 404, nil},
		{"missing skill", "GET", "/api/skills/no-such-skill", nil, 404, nil},
		{"missing skill delete", "DELETE", "/api/skills/no-such-skill", nil, 404, nil},
		{"empty project name", "POST", "/api/projects", map[string]any{"name": " "}, 400, nil},
		{"bad json", "POST", "/api/projects", "{", 400, nil},
		{"bad permission", "POST", "/api/projects", map[string]any{"name": "x", "permission_mode": "yolo"}, 400, nil},
		{"bad chrome mode", "POST", "/api/projects", map[string]any{"name": "x", "chrome_mode": "other"}, 400, nil},
		{"chrome mode mine", "POST", "/api/projects", map[string]any{"name": "x", "chrome": true, "chrome_mode": "mine"}, 200, nil},
		{"chrome mode test", "POST", "/api/projects", map[string]any{"name": "x", "chrome": true, "chrome_mode": "test"}, 200, nil},
		{"bad folder", "POST", "/api/projects", map[string]any{"name": "x", "dir": "/no/such/folder"}, 400, nil},
		{"empty card title", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": ""}, 400, nil},
		{"bad card kind", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "x", "kind": "epic"}, 400, nil},
		{"bad card priority", "PUT", fmt.Sprintf("/api/cards/%d", c.ID), map[string]any{"title": "x", "priority": "p0"}, 400, nil},
		{"bad card column", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "x", "column": "later"}, 400, nil},
		{"bad move column", "POST", fmt.Sprintf("/api/cards/%d/move", c.ID), map[string]any{"column": "later"}, 400, nil},
		{"empty memory", "POST", fmt.Sprintf("/api/projects/%d/memories", p.ID), map[string]any{"content": ""}, 400, nil},
		{"empty chat text", "POST", fmt.Sprintf("/api/sessions/%d/messages", sess.ID), map[string]any{"text": " "}, 400, nil},
		{"bad skill name", "PUT", "/api/skills/Bad_Name", map[string]any{"description": "d"}, 400, nil},
		{"skill dotted name", "GET", "/api/skills/a..b", nil, 400, nil},
		{"skill traversal get", "GET", "/api/skills/..%2F..%2Fetc", nil, 0, nil},
		{"skill traversal delete", "DELETE", "/api/skills/..%2Fplugin", nil, 0, nil},
		{"skill without description", "PUT", "/api/skills/ok-name", map[string]any{"description": " "}, 400, nil},
		{"model flag injection", "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "P", "model": "--dangerously-skip-permissions"}, 400, nil},
		{"model with spaces", "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "P", "model": "opus --verbose"}, 400, nil},
		{"model alias", "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "P", "model": "sonnet[1m]"}, 200, nil},
		{"model id", "PUT", fmt.Sprintf("/api/projects/%d", p.ID), map[string]any{"name": "P", "model": "claude-opus-5-5"}, 200, nil},
		{"oversized body", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), big, 413, nil},
		{"cross origin", "GET", "/api/projects", nil, 403, []string{"Origin", "http://evil.test"}},
		{"cross origin mcp", "POST", fmt.Sprintf("/mcp/%d", p.ID), `{"jsonrpc":"2.0","id":1,"method":"ping"}`, 403, []string{"Origin", "http://localhost:3000"}},
		{"same origin", "GET", "/api/projects", nil, 200, []string{"Origin", "http://" + testHost}},
		{"loopback ip", "GET", "/api/projects", nil, 200, []string{"Host", "127.0.0.1:7790", "Origin", "http://127.0.0.1:7790"}},
		{"ipv6 loopback", "GET", "/api/projects", nil, 200, []string{"Host", "[::1]:7790"}},
		{"plain localhost", "GET", "/api/projects", nil, 200, []string{"Host", "localhost:7790"}},
		{"dns rebinding", "GET", "/api/projects", nil, 421, []string{"Host", "evil.test:7790", "Origin", "http://evil.test:7790"}},
		{"rebinding mcp", "POST", fmt.Sprintf("/mcp/%d", p.ID), `{"jsonrpc":"2.0","id":1,"method":"ping"}`, 421, []string{"Host", "attacker.example"}},
		{"lookalike host", "GET", "/api/projects", nil, 421, []string{"Host", "khinetic.localhost.evil.test"}},
		{"lan ip", "GET", "/api/projects", nil, 421, []string{"Host", "192.168.1.5:7790"}},
		{"cross site post", "POST", "/api/pick-folder", `{}`, 403, []string{"Sec-Fetch-Site", "cross-site"}},
		{"same site post", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "x"}, 403, []string{"Sec-Fetch-Site", "same-site"}},
		{"same origin post", "POST", fmt.Sprintf("/api/projects/%d/cards", p.ID), map[string]any{"title": "x"}, 200, []string{"Sec-Fetch-Site", "same-origin"}},
		{"cross site get", "GET", "/api/projects", nil, 200, []string{"Sec-Fetch-Site", "cross-site"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r := do(t, h, tt.method, tt.path, tt.body, tt.hdr...)
			if tt.want == 0 {
				if r.Code < 300 {
					t.Fatalf("%s %s = %d, want a refusal", tt.method, tt.path, r.Code)
				}
				return
			}
			if r.Code != tt.want {
				t.Fatalf("%s %s = %d (%s), want %d", tt.method, tt.path, r.Code, strings.TrimSpace(string(r.Body)), tt.want)
			}
		})
	}
}

func TestAPIRunCardBusy(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	c := mustCard(t, a.store, p.ID, "card", "")
	s, err := a.store.CreateSession(p.ID, "#1", "pm", &c.ID)
	if err != nil {
		t.Fatal(err)
	}
	a.runner.mu.Lock()
	a.runner.runs[s.ID] = &RunState{SessionID: s.ID, ProjectID: p.ID, StartedAt: time.Now(), cancel: func() {}}
	a.runner.mu.Unlock()

	r := do(t, h, "POST", fmt.Sprintf("/api/cards/%d/run", c.ID), map[string]any{"agent": "qa"})
	if r.Code != http.StatusConflict || !strings.Contains(string(r.Body), ErrCardBusy.Error()) {
		t.Fatalf("run busy card: %d %s", r.Code, r.Body)
	}
	r = do(t, h, "GET", fmt.Sprintf("/api/projects/%d/cards", p.ID), nil)
	if !strings.Contains(string(r.Body), `"running":true`) {
		t.Fatalf("running badge data: %s", r.Body)
	}
	r = do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/messages", s.ID), map[string]any{"text": "hi"})
	if !strings.Contains(string(r.Body), "event: error") {
		t.Fatalf("chat on busy session: %s", r.Body)
	}
	r = do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/stop", s.ID), nil)
	if !strings.Contains(string(r.Body), `"stopped":true`) {
		t.Fatalf("stop: %s", r.Body)
	}
}

func TestStaticHeaders(t *testing.T) {
	a := newTestApp(t)
	r := httptest.NewRecorder()
	a.routes().ServeHTTP(r, localRequest("GET", "/", nil))
	if r.Code != http.StatusOK || !strings.Contains(r.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("static: %d csp=%q", r.Code, r.Header().Get("Content-Security-Policy"))
	}
}

func waitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func openSSE(t *testing.T, ctx context.Context, url string) *bufio.Reader {
	t.Helper()
	req, _ := http.NewRequestWithContext(ctx, "GET", url+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { res.Body.Close() })
	return bufio.NewReader(res.Body)
}

func TestSSEUnsubscribesOnDisconnect(t *testing.T) {
	a := newTestApp(t)
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	ctx, cancel := context.WithCancel(context.Background())
	rd := openSSE(t, ctx, srv.URL)
	waitFor(t, "subscribe", func() bool { return a.events.Len() == 1 })
	a.events.Publish(7)
	for {
		line, err := rd.ReadString('\n')
		if err != nil {
			t.Fatal(err)
		}
		if strings.HasPrefix(line, "data: ") {
			if !strings.Contains(line, `"project":7`) {
				t.Fatalf("event: %q", line)
			}
			break
		}
	}
	cancel()
	waitFor(t, "unsubscribe", func() bool { return a.events.Len() == 0 })
}

func TestSSEEndsOnHubClose(t *testing.T) {
	a := newTestApp(t)
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	rd := openSSE(t, context.Background(), srv.URL)
	waitFor(t, "subscribe", func() bool { return a.events.Len() == 1 })
	a.events.Close()
	done := make(chan error, 1)
	go func() {
		for {
			if _, err := rd.ReadString('\n'); err != nil {
				done <- err
				return
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("stream still open after hub close")
	}
	if ch := a.events.Subscribe(); ch == nil {
		t.Fatal("nil channel")
	} else if _, ok := <-ch; ok {
		t.Fatal("subscribe after close must return a closed channel")
	}
}

func TestFloorCountsAndRecentChats(t *testing.T) {
	a := newTestApp(t)
	p := mustProject(t, a.store, "Counts")
	for _, c := range []Card{
		{ProjectID: p.ID, Title: "a", Column: "todo", Kind: "bug"},
		{ProjectID: p.ID, Title: "b", Column: "done", Kind: "bug"},
		{ProjectID: p.ID, Title: "c", Column: "todo", Kind: "task"},
	} {
		if _, err := a.store.SaveCard(c); err != nil {
			t.Fatal(err)
		}
	}
	for i := 0; i < 8; i++ {
		if _, err := a.store.CreateSession(p.ID, fmt.Sprintf("chat %d", i), "qa", nil); err != nil {
			t.Fatal(err)
		}
	}
	r := do(t, a.routes(), "GET", "/api/floor", nil)
	var rooms []struct {
		Counts map[string]int `json:"counts"`
		Agents []floorAgent   `json:"agents"`
	}
	if err := json.Unmarshal(r.Body, &rooms); err != nil || len(rooms) != 1 {
		t.Fatalf("floor: %v %s", err, r.Body)
	}
	if c := rooms[0].Counts; c["todo"] != 2 || c["done"] != 1 || c["bugs"] != 1 {
		t.Fatalf("counts: %v", c)
	}
	if len(rooms[0].Agents) != 6 {
		t.Fatalf("want 6 recent chats, got %d", len(rooms[0].Agents))
	}
}

func TestFloorKeepsMainChatsWhenTasksAreNewer(t *testing.T) {
	a := newTestApp(t)
	p := mustProject(t, a.store, "Shop")
	card := mustCard(t, a.store, p.ID, "Check login", "doing")
	session := func(title string, card *int64, at string) Session {
		s, err := a.store.CreateSession(p.ID, title, "qa", card)
		if err != nil {
			t.Fatal(err)
		}
		when, _ := time.ParseDuration(at)
		if _, err := a.store.db.Exec(`UPDATE sessions SET updated_at=? WHERE id=?`, time.Now().Add(-when).UTC().Format(time.RFC3339), s.ID); err != nil {
			t.Fatal(err)
		}
		return s
	}
	lead := session("Plan the release", nil, "5h")
	pinned := session("Pinned task", &card.ID, "4h")
	if _, err := a.store.db.Exec(`UPDATE sessions SET pinned=1 WHERE id=?`, pinned.ID); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		session("task", &card.ID, "1h")
	}
	var rooms []struct {
		Agents []floorAgent `json:"agents"`
		Chats  []floorAgent `json:"chats"`
	}
	do(t, a.routes(), "GET", "/api/floor", nil).json(t, &rooms)
	if len(rooms) != 1 || len(rooms[0].Agents) != 6 {
		t.Fatalf("floor: %+v", rooms)
	}
	if c := rooms[0].Chats; len(c) != 2 || c[0].SessionID != pinned.ID || c[1].SessionID != lead.ID {
		t.Fatalf("chats: %+v", c)
	}
}
