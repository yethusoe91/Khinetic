package main

import (
	"database/sql"
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const templatesSchema = `
CREATE TABLE IF NOT EXISTS templates (
  id INTEGER PRIMARY KEY,
  project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  name TEXT NOT NULL,
  title TEXT NOT NULL DEFAULT '',
  body TEXT NOT NULL DEFAULT '',
  card_kind TEXT NOT NULL DEFAULT 'task',
  priority TEXT NOT NULL DEFAULT 'normal',
  agent TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
`

const (
	TemplateCard   = "card"
	TemplatePrompt = "prompt"
	maxTemplates   = 200
)

type Template struct {
	ID        int64    `json:"id"`
	ProjectID *int64   `json:"project_id"`
	Kind      string   `json:"kind"`
	Name      string   `json:"name"`
	Title     string   `json:"title"`
	Body      string   `json:"body"`
	CardKind  string   `json:"card_kind"`
	Priority  string   `json:"priority"`
	Agent     string   `json:"agent"`
	Fields    []string `json:"fields"`
	CreatedAt string   `json:"created_at"`
	UpdatedAt string   `json:"updated_at"`
}

var fieldRe = regexp.MustCompile(`\{\{\s*([^{}]{1,40}?)\s*\}\}`)

func templateFields(parts ...string) []string {
	out := []string{}
	for _, p := range parts {
		for _, m := range fieldRe.FindAllStringSubmatch(p, -1) {
			if !slices.Contains(out, m[1]) {
				out = append(out, m[1])
			}
		}
	}
	return out
}

var starterTemplates = []Template{
	{Kind: TemplateCard, Name: "Regression test plan", Title: "Regression test: {{feature}}", CardKind: "task", Priority: "normal", Agent: "qa",
		Body: "Write and run a regression test plan for **{{feature}}**.\n\n**Where:** {{url}}\n\n**Done when:**\n- Test cases cover the main flow, edge cases and error states\n- Every case is run and marked pass or fail\n- Failures are filed as bug cards with repro steps"},
	{Kind: TemplateCard, Name: "Bug report", Title: "Bug: {{summary}}", CardKind: "bug", Priority: "high",
		Body: "**Where:** {{url}}\n\n**Steps to reproduce:**\n1. \n2. \n3. \n\n**Expected:** \n\n**Actual:** \n\n**Environment:** {{browser or device}}"},
	{Kind: TemplateCard, Name: "Release checklist", Title: "Release checklist: {{version}}", CardKind: "task", Priority: "high", Agent: "pm",
		Body: "Prepare release **{{version}}**.\n\n- [ ] All cards for this release are in Done\n- [ ] Smoke test passed on staging\n- [ ] Release notes written and saved as an artifact\n- [ ] Known issues listed\n- [ ] Go / no-go recorded"},
	{Kind: TemplatePrompt, Name: "Test this page", Body: "Open {{url}} in Chrome and test {{what to test}}. Write the test cases you ran with pass or fail, and file a bug card for each failure."},
	{Kind: TemplatePrompt, Name: "Write release notes", Body: "Write release notes for {{version}} from the cards in Done. Group them into New, Improved and Fixed, in plain language for users, and save them as an artifact."},
	{Kind: TemplatePrompt, Name: "Status update", Body: "Give me a short status update for {{audience}}: what's done since {{since}}, what's in progress, what's blocked and what needs my decision."},
}

func (s *Store) seedTemplates() error {
	var done int
	_ = s.db.QueryRow(`SELECT value FROM counters WHERE name='templates_seeded'`).Scan(&done)
	if done == 1 {
		return nil
	}
	for _, t := range starterTemplates {
		if _, err := s.SaveTemplate(t); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(`INSERT INTO counters(name, value) VALUES('templates_seeded', 1) ON CONFLICT(name) DO UPDATE SET value=1`)
	return err
}

const templateCols = `id,project_id,kind,name,title,body,card_kind,priority,agent,created_at,updated_at`

func scanTemplate(row interface{ Scan(...any) error }) (Template, error) {
	var t Template
	var pid sql.NullInt64
	if err := row.Scan(&t.ID, &pid, &t.Kind, &t.Name, &t.Title, &t.Body, &t.CardKind, &t.Priority, &t.Agent, &t.CreatedAt, &t.UpdatedAt); err != nil {
		return t, err
	}
	if pid.Valid {
		t.ProjectID = &pid.Int64
	}
	t.Fields = templateFields(t.Title, t.Body)
	return t, nil
}

func (s *Store) Templates(projectID int64) ([]Template, error) {
	q := `SELECT ` + templateCols + ` FROM templates WHERE project_id IS NULL`
	args := []any{}
	if projectID > 0 {
		q += ` OR project_id=?`
		args = append(args, projectID)
	}
	rows, err := s.db.Query(q+` ORDER BY kind, lower(name), id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) AllTemplates() ([]Template, error) {
	rows, err := s.db.Query(`SELECT ` + templateCols + ` FROM templates ORDER BY kind, lower(name), id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Template{}
	for rows.Next() {
		t, err := scanTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) Template(id int64) (Template, error) {
	t, err := scanTemplate(s.db.QueryRow(`SELECT `+templateCols+` FROM templates WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

func (s *Store) SaveTemplate(t Template) (Template, error) {
	t.Name = strings.TrimSpace(t.Name)
	t.Title = strings.TrimSpace(t.Title)
	if t.CardKind == "" {
		t.CardKind = "task"
	}
	if t.Priority == "" {
		t.Priority = "normal"
	}
	switch {
	case t.Kind != TemplateCard && t.Kind != TemplatePrompt:
		return t, invalid("kind must be card or prompt")
	case t.Name == "" || len([]rune(t.Name)) > 80:
		return t, invalid("name is required, up to 80 characters")
	case t.Kind == TemplateCard && t.Title == "":
		return t, invalid("a card template needs a title")
	case t.Kind == TemplatePrompt && strings.TrimSpace(t.Body) == "":
		return t, invalid("a prompt template needs text")
	case len(t.Body) > 20000:
		return t, invalid("text is too long")
	case !slices.Contains(Kinds, t.CardKind):
		return t, invalid("unknown card kind %q", t.CardKind)
	case !slices.Contains(Priorities, t.Priority):
		return t, invalid("unknown priority %q", t.Priority)
	case t.Agent != "" && !slices.Contains(runAgents, t.Agent):
		return t, invalid("unknown agent %q", t.Agent)
	}
	if t.Kind == TemplatePrompt {
		t.Title, t.CardKind, t.Priority, t.Agent = "", "task", "normal", ""
	}
	if t.ProjectID != nil {
		if _, err := s.Project(*t.ProjectID); err != nil {
			return t, err
		}
	}
	ts := now()
	if t.ID == 0 {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM templates`).Scan(&n)
		if n >= maxTemplates {
			return t, invalid("you have %d templates; delete some first", n)
		}
		res, err := s.db.Exec(`INSERT INTO templates(project_id,kind,name,title,body,card_kind,priority,agent,created_at,updated_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			t.ProjectID, t.Kind, t.Name, t.Title, t.Body, t.CardKind, t.Priority, t.Agent, ts, ts)
		if err != nil {
			return t, err
		}
		id, _ := res.LastInsertId()
		return s.Template(id)
	}
	res, err := s.db.Exec(`UPDATE templates SET project_id=?,kind=?,name=?,title=?,body=?,card_kind=?,priority=?,agent=?,updated_at=? WHERE id=?`,
		t.ProjectID, t.Kind, t.Name, t.Title, t.Body, t.CardKind, t.Priority, t.Agent, ts, t.ID)
	if err != nil {
		return t, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return t, ErrNotFound
	}
	return s.Template(t.ID)
}

func (s *Store) DeleteTemplate(id int64) error {
	res, err := s.db.Exec(`DELETE FROM templates WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (a *App) templateRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/templates", func(w http.ResponseWriter, r *http.Request) {
		var ts []Template
		var err error
		switch q := r.URL.Query().Get("project"); q {
		case "":
			ts, err = a.store.AllTemplates()
		default:
			pid, perr := strconv.ParseInt(q, 10, 64)
			if perr != nil || pid <= 0 {
				http.Error(w, "bad project", http.StatusBadRequest)
				return
			}
			ts, err = a.store.Templates(pid)
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, ts)
	})
	save := func(w http.ResponseWriter, r *http.Request, id int64) {
		var t Template
		if err := decode(r, &t); err != nil {
			badBody(w, err, "invalid JSON body")
			return
		}
		if id != 0 {
			if _, err := a.store.Template(id); err != nil {
				fail(w, err)
				return
			}
		}
		t.ID = id
		t, err := a.store.SaveTemplate(t)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, t)
	}
	mux.HandleFunc("POST /api/templates", func(w http.ResponseWriter, r *http.Request) { save(w, r, 0) })
	mux.HandleFunc("PUT /api/templates/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, ok := pathID(r, "id")
		if !ok || id <= 0 {
			fail(w, ErrNotFound)
			return
		}
		save(w, r, id)
	})
	mux.HandleFunc("DELETE /api/templates/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if err := a.store.DeleteTemplate(id); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
}
