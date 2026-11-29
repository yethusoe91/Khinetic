package main

import (
	"errors"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

type Model struct {
	Value string `json:"value"`
	Label string `json:"label"`
}

var Models = []Model{
	{"", "Claude Code default"},
	{"opus", "Opus (most capable)"},
	{"sonnet", "Sonnet (balanced)"},
	{"haiku", "Haiku (fastest)"},
	{"claude-fable-5-2", "Fable 5.2"},
}

type SkillSource struct {
	Label string `json:"label"`
	Path  string `json:"path"`
}

type ImportSkill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Source      string `json:"source"`
	Path        string `json:"path"`
	Installed   bool   `json:"installed"`
}

const maxSkillCopy = 20 << 20

func homeDir() string {
	h, _ := os.UserHomeDir()
	return h
}

func skillRoots(folder string) []string {
	folder = filepath.Clean(expandHome(folder))
	if _, err := os.Stat(filepath.Join(folder, "SKILL.md")); err == nil {
		return []string{filepath.Dir(folder)}
	}
	out := []string{}
	for _, c := range []string{filepath.Join(folder, ".claude", "skills"), filepath.Join(folder, "skills")} {
		if st, err := os.Stat(c); err == nil && st.IsDir() {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		out = append(out, folder)
	}
	return out
}

func skillSources(projectDir, extra string) []SkillSource {
	out := []SkillSource{}
	seen := map[string]bool{}
	add := func(label, folder string) {
		if strings.TrimSpace(folder) == "" {
			return
		}
		for _, root := range skillRoots(folder) {
			if !seen[root] {
				seen[root] = true
				out = append(out, SkillSource{label, root})
			}
		}
	}
	add("Chosen folder", extra)
	add("This project's folder", projectDir)
	personal := filepath.Join(homeDir(), ".claude", "skills")
	if !seen[personal] {
		out = append(out, SkillSource{"Your Claude Code skills", personal})
	}
	return out
}

func (s Skills) Importable(sources []SkillSource) []ImportSkill {
	out := []ImportSkill{}
	for _, src := range sources {
		entries, err := os.ReadDir(src.Path)
		if err != nil {
			continue
		}
		for _, e := range entries {
			dir := filepath.Join(src.Path, e.Name())
			if st, err := os.Stat(dir); err != nil || !st.IsDir() {
				continue
			}
			raw, err := os.ReadFile(filepath.Join(dir, "SKILL.md"))
			if err != nil {
				continue
			}
			name := strings.ToLower(e.Name())
			if !skillNameRe.MatchString(name) {
				continue
			}
			desc, _ := parseSkill(string(raw))
			_, err = os.Stat(filepath.Join(s.dir, name, "SKILL.md"))
			out = append(out, ImportSkill{Name: name, Description: desc, Source: src.Path, Path: dir, Installed: err == nil})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s Skills) Import(src string, sources []SkillSource) (Skill, error) {
	src = filepath.Clean(src)
	allowed := false
	for _, x := range sources {
		if filepath.Dir(src) == filepath.Clean(x.Path) {
			allowed = true
		}
	}
	if !allowed {
		return Skill{}, invalid("%s is not in a skills folder Khinetic can import from", src)
	}
	name := strings.ToLower(filepath.Base(src))
	if !skillNameRe.MatchString(name) {
		return Skill{}, invalid("bad skill name %q", name)
	}
	if _, err := os.Stat(filepath.Join(src, "SKILL.md")); err != nil {
		return Skill{}, invalid("%s has no SKILL.md", src)
	}
	root, err := filepath.EvalSymlinks(src)
	if err != nil {
		return Skill{}, err
	}
	if err := s.ready(); err != nil {
		return Skill{}, err
	}
	if err := os.MkdirAll(filepath.Dir(s.dir), 0o755); err != nil {
		return Skill{}, err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(s.dir), ".import-")
	if err != nil {
		return Skill{}, err
	}
	defer os.RemoveAll(tmp)
	total := int64(0)
	err = filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "node_modules" {
				return filepath.SkipDir
			}
			return os.MkdirAll(filepath.Join(tmp, rel), 0o755)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if total += info.Size(); total > maxSkillCopy {
			return invalid("skill %s is larger than 20 MB", name)
		}
		return copyFile(p, filepath.Join(tmp, rel), info.Mode().Perm())
	})
	if err != nil {
		return Skill{}, err
	}
	dst := filepath.Join(s.dir, name)
	if _, err := os.Stat(dst); err == nil {
		if err := s.Delete(name); err != nil {
			return Skill{}, err
		}
	}
	if err := os.MkdirAll(s.dir, 0o755); err != nil {
		return Skill{}, err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return Skill{}, err
	}
	return s.Get(name)
}

func copyFile(src, dst string, perm fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm|0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

type dirEntry struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

func (a *App) listDirs(w http.ResponseWriter, r *http.Request) {
	home := homeDir()
	p := expandHome(strings.TrimSpace(r.URL.Query().Get("path")))
	if p == "" {
		p = home
	}
	p = filepath.Clean(p)
	if !filepath.IsAbs(p) {
		bad(w, "folder must be an absolute path or start with ~/")
		return
	}
	entries, err := os.ReadDir(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			http.Error(w, "folder "+p+" does not exist", http.StatusNotFound)
			return
		}
		fail(w, err)
		return
	}
	dirs := []dirEntry{}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		full := filepath.Join(p, e.Name())
		if st, err := os.Stat(full); err == nil && st.IsDir() {
			dirs = append(dirs, dirEntry{e.Name(), full})
		}
	}
	sort.Slice(dirs, func(i, j int) bool { return strings.ToLower(dirs[i].Name) < strings.ToLower(dirs[j].Name) })
	parent := filepath.Dir(p)
	if parent == p {
		parent = ""
	}
	writeJSON(w, map[string]any{"path": p, "display": tildePath(p), "parent": parent, "home": home, "dirs": dirs})
}

func tildePath(p string) string {
	home := homeDir()
	if p == home {
		return "~"
	}
	if rest, ok := strings.CutPrefix(p, home+string(filepath.Separator)); ok {
		return "~/" + rest
	}
	return p
}

func (a *App) importRoutes(mux *http.ServeMux, prefix string, pick func(*http.Request) (Skills, error)) {
	mux.HandleFunc("GET "+prefix+"/importable", func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		srcs := skillSources(r.URL.Query().Get("dir"), r.URL.Query().Get("src"))
		writeJSON(w, map[string]any{"sources": srcs, "skills": sk.Importable(srcs)})
	})
	mux.HandleFunc("POST "+prefix+"/import", func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		var in struct {
			Dir   string   `json:"dir"`
			Src   string   `json:"src"`
			Paths []string `json:"paths"`
		}
		if err := decode(r, &in); err != nil || len(in.Paths) == 0 {
			badBody(w, err, "pick at least one skill")
			return
		}
		srcs := skillSources(in.Dir, in.Src)
		done := []string{}
		var errs []string
		for _, p := range in.Paths {
			x, err := sk.Import(p, srcs)
			if err != nil {
				errs = append(errs, err.Error())
				continue
			}
			done = append(done, x.Name)
		}
		if len(done) == 0 {
			bad(w, strings.Join(errs, "; "))
			return
		}
		writeJSON(w, map[string]any{"imported": done, "errors": errs})
	})
}
