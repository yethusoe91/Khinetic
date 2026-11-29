package main

import (
	"errors"
	"reflect"
	"testing"
)

func TestProjectCRUD(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "Alpha")
	if p.Emoji != "📁" || p.PermissionMode != "acceptEdits" {
		t.Fatalf("defaults not applied: %+v", p)
	}
	p.Name, p.Chrome = "Beta", true
	p, err := s.SaveProject(p)
	if err != nil || p.Name != "Beta" || !p.Chrome {
		t.Fatalf("update: %+v %v", p, err)
	}
	if _, err := s.SaveProject(Project{ID: 999, Name: "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("update missing: %v", err)
	}
	ps, _ := s.Projects()
	if len(ps) != 1 {
		t.Fatalf("projects: %d", len(ps))
	}
	if _, err := s.Project(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}
}

func TestSessionsMessagesAndCascade(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	c := mustCard(t, s, p.ID, "card", "")
	sess, err := s.CreateSession(p.ID, "New chat", "qa", &c.ID)
	if err != nil || sess.Agent != "qa" || sess.CardID == nil || *sess.CardID != c.ID {
		t.Fatalf("create: %+v %v", sess, err)
	}
	if err := s.UpdateSession(sess.ID, "Renamed", "claude-1"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSession(sess.ID, "", ""); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Session(sess.ID)
	if got.Title != "Renamed" || got.ClaudeID != "claude-1" {
		t.Fatalf("update kept values: %+v", got)
	}
	for _, m := range []struct{ role, text string }{{"user", "hi"}, {"assistant", "one"}, {"assistant", "two"}} {
		if _, err := s.AddMessage(sess.ID, m.role, m.text); err != nil {
			t.Fatal(err)
		}
	}
	ms, _ := s.Messages(sess.ID)
	if len(ms) != 3 || ms[0].Content != "hi" {
		t.Fatalf("messages: %+v", ms)
	}
	if last := s.LastAssistant(sess.ID); last != "two" {
		t.Fatalf("last assistant: %q", last)
	}
	if err := s.DeleteCard(c.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.Session(sess.ID)
	if got.CardID != nil {
		t.Fatalf("card_id not cleared: %v", *got.CardID)
	}
	if _, err := s.AddMemory(&p.ID, "fact", ""); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Session(sess.ID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("session survived project delete: %v", err)
	}
	if ms, _ := s.Messages(sess.ID); len(ms) != 0 {
		t.Fatalf("messages survived: %d", len(ms))
	}
	if mem, _ := s.Memories(p.ID, ""); len(mem) != 0 {
		t.Fatalf("memories survived: %d", len(mem))
	}
}

func TestSaveCardDefaultsAndValidation(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	c := mustCard(t, s, p.ID, "a", "")
	if c.Column != "todo" || c.Kind != "task" || c.Priority != "normal" {
		t.Fatalf("defaults: %+v", c)
	}
	tests := []struct {
		name string
		card Card
	}{
		{"empty title", Card{ProjectID: p.ID, Title: "  "}},
		{"bad column", Card{ProjectID: p.ID, Title: "x", Column: "later"}},
		{"bad kind", Card{ProjectID: p.ID, Title: "x", Kind: "epic"}},
		{"bad priority", Card{ProjectID: p.ID, Title: "x", Priority: "p0"}},
		{"bad kind on update", Card{ID: c.ID, ProjectID: p.ID, Title: "x", Kind: "epic"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if _, err := s.SaveCard(tt.card); !errors.Is(err, ErrInvalid) {
				t.Fatalf("want ErrInvalid, got %v", err)
			}
		})
	}
	c.Title, c.Kind, c.Priority, c.Body = "b", "bug", "urgent", "body"
	u, err := s.SaveCard(c)
	if err != nil || u.Title != "b" || u.Kind != "bug" || u.Priority != "urgent" || u.Body != "body" {
		t.Fatalf("update: %+v %v", u, err)
	}
	if _, err := s.Card(999); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
}

func colIDs(t *testing.T, s *Store, pid int64, col string) []int64 {
	t.Helper()
	cs, err := s.Cards(pid)
	if err != nil {
		t.Fatal(err)
	}
	out := []int64{}
	for i, c := range cs {
		if c.Column != col {
			continue
		}
		if i > 0 && cs[i-1].Column == col && cs[i-1].Position >= c.Position {
			t.Fatalf("positions not increasing in %s: %+v", col, cs)
		}
		out = append(out, c.ID)
	}
	return out
}

func TestMoveCardOrdering(t *testing.T) {
	tests := []struct {
		name      string
		move      int
		col       string
		pos       int
		wantTodo  []int
		wantDoing []int
	}{
		{"top to bottom", 0, "todo", 2, []int{1, 2, 0}, []int{3}},
		{"bottom to top", 2, "todo", 0, []int{2, 0, 1}, []int{3}},
		{"middle stays", 1, "todo", 1, []int{0, 1, 2}, []int{3}},
		{"negative goes last", 0, "todo", -1, []int{1, 2, 0}, []int{3}},
		{"too large goes last", 0, "todo", 99, []int{1, 2, 0}, []int{3}},
		{"across columns top", 1, "doing", 0, []int{0, 2}, []int{1, 3}},
		{"across columns end", 1, "doing", -1, []int{0, 2}, []int{3, 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := newTestStore(t)
			p := mustProject(t, s, "P")
			ids := []int64{}
			for i, col := range []string{"todo", "todo", "todo", "doing"} {
				ids = append(ids, mustCard(t, s, p.ID, string(rune('a'+i)), col).ID)
			}
			c, err := s.MoveCard(ids[tt.move], tt.col, tt.pos)
			if err != nil || c.Column != tt.col {
				t.Fatalf("move: %+v %v", c, err)
			}
			want := func(idx []int) []int64 {
				out := []int64{}
				for _, i := range idx {
					out = append(out, ids[i])
				}
				return out
			}
			if got := colIDs(t, s, p.ID, "todo"); !reflect.DeepEqual(got, want(tt.wantTodo)) {
				t.Errorf("todo = %v, want %v", got, want(tt.wantTodo))
			}
			if got := colIDs(t, s, p.ID, "doing"); !reflect.DeepEqual(got, want(tt.wantDoing)) {
				t.Errorf("doing = %v, want %v", got, want(tt.wantDoing))
			}
		})
	}
}

func TestMoveCardErrors(t *testing.T) {
	s := newTestStore(t)
	p := mustProject(t, s, "P")
	c := mustCard(t, s, p.ID, "a", "")
	if _, err := s.MoveCard(c.ID, "nowhere", 0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("bad column: %v", err)
	}
	if _, err := s.MoveCard(999, "todo", 0); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing card: %v", err)
	}
}

func TestMemories(t *testing.T) {
	s := newTestStore(t)
	a := mustProject(t, s, "A")
	b := mustProject(t, s, "B")
	if _, err := s.AddMemory(&a.ID, "login uses OTP", "auth"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMemory(nil, "The team prefers tables", "style"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddMemory(&b.ID, "B only", ""); err != nil {
		t.Fatal(err)
	}
	all, _ := s.Memories(a.ID, "")
	if len(all) != 2 || all[0].ProjectID == nil || all[1].ProjectID != nil {
		t.Fatalf("project first then global: %+v", all)
	}
	hit, _ := s.Memories(a.ID, "auth")
	if len(hit) != 1 || hit[0].Content != "login uses OTP" {
		t.Fatalf("tag search: %+v", hit)
	}
	if miss, _ := s.Memories(a.ID, "nothing-here"); len(miss) != 0 {
		t.Fatalf("miss: %+v", miss)
	}
	if err := s.DeleteMemory(all[0].ID); err != nil {
		t.Fatal(err)
	}
	if left, _ := s.Memories(a.ID, ""); len(left) != 1 {
		t.Fatalf("after delete: %+v", left)
	}
}
