package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

const agentNotesSchema = `
CREATE TABLE IF NOT EXISTS agent_notes (
  project_id INTEGER NOT NULL DEFAULT 0,
  agent TEXT NOT NULL,
  body TEXT NOT NULL,
  updated_at TEXT NOT NULL,
  PRIMARY KEY (project_id, agent)
);
`

const maxAgentNote = 4000

func knownAgent(key string) bool {
	return slices.ContainsFunc(Personas, func(p Persona) bool { return p.Key == key })
}

func (s *Store) AgentNote(projectID int64, agent string) string {
	var b string
	_ = s.db.QueryRow(`SELECT body FROM agent_notes WHERE project_id=? AND agent=?`, projectID, agent).Scan(&b)
	return b
}

func (s *Store) SetAgentNote(projectID int64, agent, body string) error {
	body = strings.TrimSpace(body)
	if !knownAgent(agent) {
		return invalid("unknown agent %q", agent)
	}
	if len([]rune(body)) > maxAgentNote {
		return invalid("instructions are longer than %d characters", maxAgentNote)
	}
	if body == "" {
		_, err := s.db.Exec(`DELETE FROM agent_notes WHERE project_id=? AND agent=?`, projectID, agent)
		return err
	}
	_, err := s.db.Exec(`INSERT INTO agent_notes(project_id,agent,body,updated_at) VALUES(?,?,?,?)
ON CONFLICT(project_id,agent) DO UPDATE SET body=excluded.body, updated_at=excluded.updated_at`, projectID, agent, body, now())
	return err
}

func (s *Store) AddAgentNote(projectID int64, agent, line string) error {
	line = strings.TrimSpace(line)
	if line == "" {
		return invalid("instruction is empty")
	}
	old := s.AgentNote(projectID, agent)
	if old != "" {
		line = old + "\n" + line
	}
	return s.SetAgentNote(projectID, agent, line)
}

func agentPrompt(p Project, agent, global, project string) string {
	var b strings.Builder
	b.WriteString(persona(agent).Prompt)
	fmt.Fprintf(&b, "\n\nYou work inside Khinetic, project %q (id %d). The khinetic MCP tools hold this project's board (columns: %s) and shared memory. Check the board with board_list before answering status questions. Suggest new cards with board_propose, not as a text list. The user also has a personal notepad on Khinetic's Home page: when they ask to note something, add a to-do, or be reminded of something, use notes_add (with remind_at for a time) instead of the board, which is for project work. If this chat's title is vague or a pasted link, rename it with chat_rename after your first reply. When you offer the user choices, end with a short numbered list (2 to 5 options). Save anything the user will read, reuse or share (report, test plan, test cases, release note, checklist, diagram, small HTML tool) with artifact_save and mention its title. When the user corrects how you work in a way that should hold for future chats (format, structure, tone, steps you must follow), suggest a standing instruction with role_propose; use remember for facts instead. Keep replies short.", p.Name, p.ID, strings.Join(Columns, ", "))
	if global == "" && project == "" {
		return b.String()
	}
	b.WriteString("\n\nThe user's standing instructions for your role. Follow them; they win over the defaults above:")
	if global != "" {
		b.WriteString("\n" + global)
	}
	if project != "" {
		b.WriteString("\n\nFor this project:\n" + project)
	}
	return b.String()
}

type RoleNote struct {
	Agent  string `json:"agent"`
	Scope  string `json:"scope"`
	Text   string `json:"text"`
	Why    string `json:"why,omitempty"`
	Status string `json:"status,omitempty"`
}

func parseRoleNote(agent string, args map[string]any) (RoleNote, error) {
	n := RoleNote{Agent: agent, Scope: argStr(args, "scope"), Text: strings.TrimSpace(argStr(args, "text")), Why: strings.TrimSpace(argStr(args, "why"))}
	if n.Text == "" {
		return n, fmt.Errorf("text is required: the instruction to add, one or two sentences")
	}
	if len([]rune(n.Text)) > 500 {
		return n, fmt.Errorf("keep the instruction under 500 characters")
	}
	if n.Scope != "all" {
		n.Scope = "project"
	}
	return n, nil
}

func noteScope(scope string, projectID int64) int64 {
	if scope == "all" {
		return 0
	}
	return projectID
}

type agentView struct {
	Key     string `json:"key"`
	Name    string `json:"name"`
	Base    string `json:"base"`
	Global  string `json:"global"`
	Project string `json:"project"`
	Prompt  string `json:"prompt"`
}

func (a *App) agentRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/agents", func(w http.ResponseWriter, r *http.Request) {
		p := Project{Name: "<project>"}
		if v := r.URL.Query().Get("project"); v != "" {
			id, _ := strconv.ParseInt(v, 10, 64)
			var err error
			if p, err = a.store.Project(id); err != nil {
				fail(w, err)
				return
			}
		}
		out := []agentView{}
		for _, x := range Personas {
			g := a.store.AgentNote(0, x.Key)
			pr := ""
			if p.ID != 0 {
				pr = a.store.AgentNote(p.ID, x.Key)
			}
			out = append(out, agentView{Key: x.Key, Name: x.Name, Base: x.Prompt, Global: g, Project: pr, Prompt: agentPrompt(p, x.Key, g, pr)})
		}
		writeJSON(w, out)
	})
	mux.HandleFunc("PUT /api/agents/{key}/notes", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			ProjectID int64  `json:"project_id"`
			Body      string `json:"body"`
		}
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		if in.ProjectID != 0 {
			if _, err := a.store.Project(in.ProjectID); err != nil {
				fail(w, err)
				return
			}
		}
		if err := a.store.SetAgentNote(in.ProjectID, r.PathValue("key"), in.Body); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("POST /api/sessions/{id}/role-notes/{msg}", a.answerRoleNote)
}

func (a *App) answerRoleNote(w http.ResponseWriter, r *http.Request) {
	sid, _ := pathID(r, "id")
	mid, _ := pathID(r, "msg")
	var in struct {
		Action string `json:"action"`
		Text   string `json:"text"`
		Scope  string `json:"scope"`
	}
	if err := decode(r, &in); err != nil || (in.Action != "add" && in.Action != "dismiss") {
		badBody(w, err, "action must be add or dismiss")
		return
	}
	s, err := a.store.Session(sid)
	if err != nil {
		fail(w, err)
		return
	}
	m, err := a.store.Message(mid)
	if err != nil || m.SessionID != sid || m.Role != "role_note" {
		fail(w, ErrNotFound)
		return
	}
	var n RoleNote
	if err := json.Unmarshal([]byte(m.Content), &n); err != nil {
		fail(w, errors.New("broken suggestion"))
		return
	}
	if n.Status != "" {
		fail(w, invalid("this suggestion was already answered"))
		return
	}
	if in.Action == "add" {
		if t := strings.TrimSpace(in.Text); t != "" {
			n.Text = t
		}
		if in.Scope == "all" || in.Scope == "project" {
			n.Scope = in.Scope
		}
		if err := a.store.AddAgentNote(noteScope(n.Scope, s.ProjectID), n.Agent, n.Text); err != nil {
			fail(w, err)
			return
		}
		n.Status = "added"
	} else {
		n.Status = "dismissed"
	}
	raw, _ := json.Marshal(n)
	if err := a.store.UpdateMessage(mid, string(raw)); err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, map[string]any{"note": n})
}
