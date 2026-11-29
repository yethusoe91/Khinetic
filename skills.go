package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type Skill struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Body        string `json:"body,omitempty"`
	Path        string `json:"path"`
}

var skillNameRe = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,63}$`)

type Skills struct {
	dir, trash, plugin string
	pid                int64
}

func (s Skills) List() ([]Skill, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, os.ErrNotExist) {
		return []Skill{}, nil
	}
	if err != nil {
		return nil, err
	}
	out := []Skill{}
	for _, e := range entries {
		if !e.IsDir() && e.Type()&os.ModeSymlink == 0 {
			continue
		}
		sk, err := s.Get(e.Name())
		if err != nil {
			continue
		}
		sk.Body = ""
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

func (s Skills) Get(name string) (Skill, error) {
	if !skillNameRe.MatchString(name) {
		return Skill{}, invalid("bad skill name %q", name)
	}
	path := filepath.Join(s.dir, name, "SKILL.md")
	raw, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, err
	}
	desc, body := parseSkill(string(raw))
	return Skill{Name: name, Description: desc, Body: body, Path: path}, nil
}

func parseSkill(raw string) (desc, body string) {
	if !strings.HasPrefix(raw, "---") {
		return "", raw
	}
	rest := strings.TrimPrefix(raw[3:], "\n")
	end := strings.Index(rest, "\n---")
	if end < 0 {
		return "", raw
	}
	for _, line := range strings.Split(rest[:end], "\n") {
		if v, ok := strings.CutPrefix(line, "description:"); ok {
			v = strings.TrimSpace(v)
			if u, err := strconv.Unquote(v); err == nil && strings.HasPrefix(v, `"`) {
				desc = u
			} else {
				desc = strings.Trim(v, `"'`)
			}
		}
	}
	body = strings.TrimLeft(rest[end+4:], "\n")
	return desc, body
}

func (s Skills) Save(sk Skill) (Skill, error) {
	if !skillNameRe.MatchString(sk.Name) {
		return sk, invalid("skill name must be lowercase letters, digits and dashes, like write-test-cases")
	}
	desc := strings.Join(strings.Fields(sk.Description), " ")
	if desc == "" {
		return sk, invalid("description is required: it tells agents when to use the skill")
	}
	if err := s.ready(); err != nil {
		return sk, err
	}
	dir := filepath.Join(s.dir, sk.Name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return sk, err
	}
	content := fmt.Sprintf("---\nname: %s\ndescription: %q\n---\n\n%s\n", sk.Name, desc, strings.TrimSpace(sk.Body))
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(content), 0o644); err != nil {
		return sk, err
	}
	return s.Get(sk.Name)
}

func (s Skills) Delete(name string) error {
	if !skillNameRe.MatchString(name) {
		return invalid("bad skill name %q", name)
	}
	if err := os.MkdirAll(s.trash, 0o755); err != nil {
		return err
	}
	dst := filepath.Join(s.trash, fmt.Sprintf("%s-%d", name, time.Now().Unix()))
	return os.Rename(filepath.Join(s.dir, name), dst)
}

var starterSkills = []Skill{
	{Name: "write-test-cases", Description: "Write structured QA test cases from a feature, user story or requirement. Use when asked for test cases, a test plan, test scenarios or QA coverage.", Body: `# Write test cases

1. Restate the feature in one sentence and list any assumptions.
2. Cover: happy path, validation and boundary values, negative cases, permissions/roles, empty and error states, and cross-platform (web / iOS / Android) where relevant.
3. Output a markdown table with columns: ID, Title, Preconditions, Steps, Test data, Expected result, Priority.
4. Use IDs like TC-01, TC-02.
5. End with "Open questions" for anything the requirement leaves unclear.
6. If the user agrees, add one board card per test area with board_add (kind "task", column "qa").`},
	{Name: "bug-report", Description: "Turn a rough description of a problem into a clear, reproducible bug report. Use when the user reports a bug, a defect, broken behaviour or a failed test.", Body: `# Bug report

Ask only for what is missing, then write:

- **Title:** [Area] what is broken, in under 80 characters
- **Environment:** app/site, version or build, device, OS, browser, account used
- **Steps to reproduce:** numbered, starting from a known state
- **Expected result**
- **Actual result**
- **Severity:** blocker / critical / major / minor / trivial, with one line of reasoning
- **Evidence:** screenshots, logs or links the user gave

Then offer to add it to the board with board_add (kind "bug", column "todo", priority from severity).`},
	{Name: "user-story", Description: "Write user stories with acceptance criteria from a feature idea or requirement. Use when asked for a user story, acceptance criteria, an epic breakdown or a PRD section.", Body: `# User story

For each story:

**As a** <role>, **I want** <capability>, **so that** <benefit>.

**Acceptance criteria** (Given / When / Then), 3 to 7 per story, each testable.

**Out of scope:** what this story does not cover.

Keep stories small enough to finish in a few days. For an epic, list the stories in delivery order. Offer to add them to the board with board_add (kind "story").`},
	{Name: "status-update", Description: "Write a short project status update from the board and recent work. Use when asked for a status update, weekly report, standup notes or a summary for a manager.", Body: `# Status update

1. Read the board with board_list.
2. Write:
   - **Summary:** one or two sentences, with an overall status of on track / at risk / blocked
   - **Done** since last update
   - **In progress** (doing and qa columns)
   - **Risks and blockers**, each with an owner or next step
   - **Next**
3. Keep it under 200 words unless asked for more. Plain language, no jargon.`},
}

func ensureManifest(pluginDir, name, desc string) error {
	manifest := filepath.Join(pluginDir, ".claude-plugin", "plugin.json")
	if _, err := os.Stat(manifest); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(manifest), 0o755); err != nil {
		return err
	}
	body := fmt.Sprintf(`{"name":%q,"version":"0.1.0","description":%q}`+"\n", name, desc)
	return os.WriteFile(manifest, []byte(body), 0o644)
}

func projectPluginDir(dataDir string, pid int64) string {
	return filepath.Join(dataDir, "projects", strconv.FormatInt(pid, 10), "plugin")
}

func projectSkills(dataDir string, pid int64) Skills {
	return Skills{
		dir:    filepath.Join(projectPluginDir(dataDir, pid), "skills"),
		trash:  filepath.Join(dataDir, "trash", "projects", strconv.FormatInt(pid, 10), "skills"),
		plugin: projectPluginDir(dataDir, pid),
		pid:    pid,
	}
}

func (s Skills) ready() error {
	if s.plugin == "" {
		return nil
	}
	return ensureManifest(s.plugin, fmt.Sprintf("khinetic-project-%d", s.pid), "Skills for one Khinetic project")
}

func hasSkills(dir string) bool {
	entries, err := os.ReadDir(dir)
	return err == nil && len(entries) > 0
}

func (s Skills) Init(pluginDir string) error {
	if err := ensureManifest(pluginDir, "khinetic", "Skills shared by every Khinetic agent"); err != nil {
		return err
	}
	if _, err := os.Stat(s.dir); errors.Is(err, os.ErrNotExist) {
		s.SeedStarters()
	}
	return nil
}

func (s Skills) SeedStarters() {
	for _, sk := range starterSkills {
		if _, err := os.Stat(filepath.Join(s.dir, sk.Name)); err == nil {
			continue
		}
		_, _ = s.Save(sk)
	}
}
