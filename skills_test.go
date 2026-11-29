package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func testSkills(t *testing.T) Skills {
	t.Helper()
	dir := t.TempDir()
	s := Skills{dir: filepath.Join(dir, "plugin", "skills"), trash: filepath.Join(dir, "trash", "skills")}
	if err := s.Init(filepath.Join(dir, "plugin")); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSkillNames(t *testing.T) {
	tests := []struct {
		name string
		ok   bool
	}{
		{"write-test-cases", true},
		{"a", true},
		{"a-b1", true},
		{"9lives", true},
		{"", false},
		{"-lead", false},
		{"Upper", false},
		{"under_score", false},
		{"a.b", false},
		{"a..b", false},
		{".", false},
		{"..", false},
		{"../x", false},
		{"a/b", false},
		{`a\b`, false},
		{"/etc", false},
		{"sp ace", false},
		{"a\nb", false},
		{string(make([]byte, 65)), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := skillNameRe.MatchString(tt.name); got != tt.ok {
				t.Fatalf("match(%q) = %v, want %v", tt.name, got, tt.ok)
			}
		})
	}
}

func TestSkillsTraversalRejected(t *testing.T) {
	s := testSkills(t)
	outside := filepath.Join(filepath.Dir(s.dir), "outside")
	if err := os.MkdirAll(outside, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(outside, "SKILL.md"), []byte("---\ndescription: x\n---\nsecret"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"../outside", "..", "../../trash", "/tmp/x", "a/../../outside"} {
		if _, err := s.Get(name); !errors.Is(err, ErrInvalid) {
			t.Errorf("Get(%q): %v", name, err)
		}
		if _, err := s.Save(Skill{Name: name, Description: "d", Body: "b"}); !errors.Is(err, ErrInvalid) {
			t.Errorf("Save(%q): %v", name, err)
		}
		if err := s.Delete(name); !errors.Is(err, ErrInvalid) {
			t.Errorf("Delete(%q): %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(outside, "SKILL.md")); err != nil {
		t.Fatalf("outside file touched: %v", err)
	}
}

func TestSkillsCRUD(t *testing.T) {
	s := testSkills(t)
	list, err := s.List()
	if err != nil || len(list) != len(starterSkills) {
		t.Fatalf("starters: %d %v", len(list), err)
	}
	if list[0].Body != "" {
		t.Fatal("List must not include bodies")
	}
	sk, err := s.Save(Skill{Name: "smoke-test", Description: `Run a "quick" smoke   test`, Body: "# Steps\n\n1. Open app\n"})
	if err != nil {
		t.Fatal(err)
	}
	if sk.Description != `Run a "quick" smoke test` || sk.Body != "# Steps\n\n1. Open app\n" {
		t.Fatalf("round trip: %+v", sk)
	}
	if _, err := s.Save(Skill{Name: "no-desc", Description: "  "}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing description: %v", err)
	}
	if err := s.Delete("smoke-test"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Get("smoke-test"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("after delete: %v", err)
	}
	trash, _ := os.ReadDir(s.trash)
	if len(trash) != 1 {
		t.Fatalf("trash: %d entries", len(trash))
	}
	if err := s.Delete("smoke-test"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("delete twice: %v", err)
	}
}

func TestParseSkill(t *testing.T) {
	tests := []struct {
		raw, desc, body string
	}{
		{"---\nname: x\ndescription: \"a \\\"b\\\"\"\n---\n\nbody", `a "b"`, "body"},
		{"---\ndescription: 'single'\n---\nbody", "single", "body"},
		{"---\ndescription: plain words\n---\n", "plain words", ""},
		{"no front matter", "", "no front matter"},
		{"---\nunterminated", "", "---\nunterminated"},
	}
	for _, tt := range tests {
		d, b := parseSkill(tt.raw)
		if d != tt.desc || b != tt.body {
			t.Errorf("parseSkill(%q) = %q, %q; want %q, %q", tt.raw, d, b, tt.desc, tt.body)
		}
	}
}
