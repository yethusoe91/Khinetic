package main

import (
	"net/http"
	"strconv"
	"strings"
)

type SearchHit struct {
	Kind        string `json:"kind"`
	ID          int64  `json:"id"`
	ProjectID   *int64 `json:"project_id"`
	ProjectName string `json:"project_name"`
	Title       string `json:"title"`
	Snippet     string `json:"snippet"`
	Tag         string `json:"tag,omitempty"`
	UpdatedAt   string `json:"updated_at"`
}

type SearchResult struct {
	Cards     []SearchHit `json:"cards"`
	Chats     []SearchHit `json:"chats"`
	Memories  []SearchHit `json:"memories"`
	Artifacts []SearchHit `json:"artifacts"`
}

const searchLimit = 8

var likeEscaper = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)

func likeAll(expr string, terms []string) (string, []any) {
	parts := make([]string, len(terms))
	args := make([]any, len(terms))
	for i, t := range terms {
		parts[i] = expr + ` LIKE ? ESCAPE '\'`
		args[i] = "%" + likeEscaper.Replace(t) + "%"
	}
	return "(" + strings.Join(parts, " AND ") + ")", args
}

func snippet(text string, terms []string, width int) string {
	text = strings.Join(strings.Fields(text), " ")
	r := []rune(text)
	lower := []rune(strings.ToLower(text))
	at := -1
	for _, t := range terms {
		tr := []rune(strings.ToLower(t))
		for i := 0; i+len(tr) <= len(lower); i++ {
			if string(lower[i:i+len(tr)]) == string(tr) {
				if at < 0 || i < at {
					at = i
				}
				break
			}
		}
	}
	if at < 0 {
		at = 0
	}
	start := max(0, at-width/3)
	end := min(len(r), start+width)
	out := string(r[start:end])
	if start > 0 {
		out = "…" + out
	}
	if end < len(r) {
		out += "…"
	}
	return out
}

func (s *Store) Search(query string, projectID int64) (SearchResult, error) {
	res := SearchResult{Cards: []SearchHit{}, Chats: []SearchHit{}, Memories: []SearchHit{}, Artifacts: []SearchHit{}}
	terms := strings.Fields(query)
	if len(terms) == 0 {
		return res, nil
	}
	scope := func(col string) (string, []any) {
		if projectID == 0 {
			return "", nil
		}
		return " AND " + col + "=?", []any{projectID}
	}
	type spec struct {
		dst   *[]SearchHit
		kind  string
		build func() (string, []any)
	}
	specs := []spec{
		{&res.Cards, "card", func() (string, []any) {
			w, a := likeAll(`(c.title || ' ' || c.body)`, terms)
			sc, sa := scope("c.project_id")
			return `SELECT c.id, c.project_id, p.name, c.title, c.body, c.col, c.updated_at FROM cards c JOIN projects p ON p.id=c.project_id
				WHERE ` + w + sc + ` ORDER BY c.updated_at DESC LIMIT ?`, append(append(a, sa...), searchLimit)
		}},
		{&res.Chats, "chat", func() (string, []any) {
			wt, at := likeAll(`s.title`, terms)
			wm, am := likeAll(`m.content`, terms)
			sc, sa := scope("s.project_id")
			args := append(append([]any{}, am...), at...)
			args = append(append(args, sa...), searchLimit)
			return `SELECT * FROM (SELECT s.id, s.project_id, p.name, s.title,
				COALESCE((SELECT m.content FROM messages m WHERE m.session_id=s.id AND m.role IN ('user','assistant','note') AND ` + wm + ` ORDER BY m.id DESC LIMIT 1), '') AS hit,
				s.agent, s.updated_at FROM sessions s JOIN projects p ON p.id=s.project_id) s
				WHERE (hit != '' OR ` + wt + `)` + sc + ` ORDER BY s.updated_at DESC LIMIT ?`, args
		}},
		{&res.Memories, "memory", func() (string, []any) {
			w, a := likeAll(`(m.content || ' ' || m.tags)`, terms)
			sc, sa := "", []any{}
			if projectID != 0 {
				sc, sa = " AND (m.project_id IS NULL OR m.project_id=?)", []any{projectID}
			}
			return `SELECT m.id, m.project_id, COALESCE(p.name,''), '', m.content, m.tags, m.created_at FROM memories m LEFT JOIN projects p ON p.id=m.project_id
				WHERE ` + w + sc + ` ORDER BY m.id DESC LIMIT ?`, append(append(a, sa...), searchLimit)
		}},
		{&res.Artifacts, "artifact", func() (string, []any) {
			w, a := likeAll(`(x.title || ' ' || x.content)`, terms)
			sc, sa := scope("x.project_id")
			return `SELECT x.id, x.project_id, p.name, x.title, x.content, x.kind, x.updated_at FROM artifacts x JOIN projects p ON p.id=x.project_id
				WHERE ` + w + sc + ` ORDER BY x.updated_at DESC LIMIT ?`, append(append(a, sa...), searchLimit)
		}},
	}
	for _, sp := range specs {
		q, args := sp.build()
		rows, err := s.db.Query(q, args...)
		if err != nil {
			return res, err
		}
		for rows.Next() {
			h := SearchHit{Kind: sp.kind}
			var body string
			if err := rows.Scan(&h.ID, &h.ProjectID, &h.ProjectName, &h.Title, &body, &h.Tag, &h.UpdatedAt); err != nil {
				rows.Close()
				return res, err
			}
			if body == "" {
				body = h.Title
			}
			h.Snippet = snippet(body, terms, 140)
			*sp.dst = append(*sp.dst, h)
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return res, err
		}
	}
	return res, nil
}

func (a *App) search(w http.ResponseWriter, r *http.Request) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(q)) > 200 {
		bad(w, "search is too long")
		return
	}
	pid, _ := strconv.ParseInt(r.URL.Query().Get("project"), 10, 64)
	res, err := a.store.Search(q, pid)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, res)
}
