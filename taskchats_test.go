package main

import (
	"path/filepath"
	"testing"
)

func TestTaskParentIsTheMainChat(t *testing.T) {
	s, err := OpenStore(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	p, _ := s.SaveProject(Project{Name: "A"})
	other, _ := s.SaveProject(Project{Name: "B"})
	main, _ := s.CreateSession(p.ID, "Main", "lead", nil)
	c, err := s.SaveCard(Card{ProjectID: p.ID, Title: "One", FromChat: &main.ID})
	if err != nil || c.FromChat == nil || *c.FromChat != main.ID {
		t.Fatalf("card chat %v %v", c.FromChat, err)
	}
	task, _ := s.CreateSession(p.ID, "#1 One", "qa", &c.ID)
	if got := s.mainChat(p.ID, task.ID); got != 0 {
		t.Fatalf("orphan task has main chat %d", got)
	}
	if err := s.SetSessionParent(task.ID, main.ID); err != nil {
		t.Fatal(err)
	}
	if got := s.mainChat(p.ID, task.ID); got != main.ID {
		t.Fatalf("main chat %d, want %d", got, main.ID)
	}
	if got := s.mainChat(other.ID, main.ID); got != 0 {
		t.Fatalf("chat from another project used: %d", got)
	}
	if err := s.DeleteSession(main.ID); err != nil {
		t.Fatal(err)
	}
	if x, err := s.Session(task.ID); err != nil || x.ParentID != nil {
		t.Fatalf("task after deleting its main chat: %v %v", x.ParentID, err)
	}
}

func TestOldTasksAreLinkedOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	p, _ := s.SaveProject(Project{Name: "A"})
	run, _ := s.CreateSession(p.ID, "Ran it", "lead", nil)
	prop, _ := s.CreateSession(p.ID, "Proposed it", "lead", nil)
	a, _ := s.SaveCard(Card{ProjectID: p.ID, Title: "Run by tool"})
	b, _ := s.SaveCard(Card{ProjectID: p.ID, Title: "From proposal"})
	c, _ := s.SaveCard(Card{ProjectID: p.ID, Title: "From the board"})
	ids := map[string]int64{}
	for _, x := range []Card{a, b, c} {
		ss, _ := s.CreateSession(p.ID, x.Title, "qa", &x.ID)
		ids[x.Title] = ss.ID
	}
	exec := func(q string, args ...any) {
		if _, err := s.db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`UPDATE sessions SET created_at='2026-01-01T10:00:00Z' WHERE id=?`, ids["Run by tool"])
	exec(`UPDATE sessions SET created_at='2026-01-01T11:00:00Z' WHERE id IN (?,?)`, ids["From proposal"], ids["From the board"])
	exec(`INSERT INTO messages(session_id,role,content,created_at) VALUES(?,'tool','task run','2026-01-01T09:59:59Z')`, run.ID)
	exec(`INSERT INTO messages(session_id,role,content,created_at) VALUES(?,'proposal',json_object('cards',json_array(json_object('title','x','card_id',?))),'2026-01-01T08:00:00Z')`, prop.ID, b.ID)
	exec(`DELETE FROM counters WHERE name='task_parents'`)
	s.db.Close()

	if s, err = OpenStore(path); err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	for title, want := range map[string]int64{"Run by tool": run.ID, "From proposal": prop.ID, "From the board": 0} {
		x, _ := s.Session(ids[title])
		got := int64(0)
		if x.ParentID != nil {
			got = *x.ParentID
		}
		if got != want {
			t.Errorf("%s: parent %d, want %d", title, got, want)
		}
	}
}
