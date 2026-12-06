package main

import (
	"path/filepath"
	"testing"
)

func TestDefaultProjectIconsResetOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "k.db")
	s, err := OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	auto, _ := s.SaveProject(Project{Name: "Auto"})
	picked, _ := s.SaveProject(Project{Name: "Picked", Emoji: "🚀"})
	if _, err := s.db.Exec(`UPDATE projects SET emoji='🌱' WHERE id=?`, auto.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.db.Exec(`DELETE FROM counters WHERE name='default_icons'`); err != nil {
		t.Fatal(err)
	}
	s.db.Close()

	s, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Project(auto.ID); p.Emoji != "" {
		t.Fatalf("auto icon kept: %q", p.Emoji)
	}
	if p, _ := s.Project(picked.ID); p.Emoji != "🚀" {
		t.Fatalf("picked icon lost: %q", p.Emoji)
	}
	if _, err := s.db.Exec(`UPDATE projects SET emoji='🌱' WHERE id=?`, auto.ID); err != nil {
		t.Fatal(err)
	}
	s.db.Close()

	s, err = OpenStore(path)
	if err != nil {
		t.Fatal(err)
	}
	defer s.db.Close()
	if p, _ := s.Project(auto.ID); p.Emoji != "🌱" {
		t.Fatalf("icon picked after the switch was reset: %q", p.Emoji)
	}
}
