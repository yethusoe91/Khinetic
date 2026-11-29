package main

import (
	"encoding/json"
	"net/http"
)

type RunNotice struct {
	AgentRun
	ProjectName  string `json:"project_name"`
	CardTitle    string `json:"card_title"`
	SessionTitle string `json:"session_title"`
}

const noticeQuery = `SELECT r.id,r.project_id,r.session_id,r.card_id,r.agent,r.status,r.error,r.cost_usd,r.input_tokens,r.output_tokens,
	r.cache_read_tokens,r.cache_write_tokens,r.turns,r.started_at,r.ended_at,p.name,COALESCE(c.title,''),COALESCE(s.title,'')
	FROM runs r JOIN projects p ON p.id=r.project_id LEFT JOIN cards c ON c.id=r.card_id LEFT JOIN sessions s ON s.id=r.session_id `

func (s *Store) notices(where string, args ...any) ([]RunNotice, error) {
	rows, err := s.db.Query(noticeQuery+where, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []RunNotice{}
	for rows.Next() {
		var x RunNotice
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.SessionID, &x.CardID, &x.Agent, &x.Status, &x.Error, &x.CostUSD,
			&x.InputTokens, &x.OutputTokens, &x.CacheRead, &x.CacheWrite, &x.Turns, &x.StartedAt, &x.EndedAt,
			&x.ProjectName, &x.CardTitle, &x.SessionTitle); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) RunNotice(id int64) (RunNotice, error) {
	xs, err := s.notices(`WHERE r.id=?`, id)
	if err != nil {
		return RunNotice{}, err
	}
	if len(xs) == 0 {
		return RunNotice{}, ErrNotFound
	}
	return xs[0], nil
}

func (s *Store) UnseenRuns() ([]RunNotice, error) {
	return s.notices(`WHERE r.seen=0 AND r.status!=? AND r.card_id IS NOT NULL ORDER BY r.id DESC LIMIT 100`, RunRunning)
}

func (s *Store) MarkRunsSeen(col string, id int64) (int64, error) {
	q := map[string]string{
		"session": `UPDATE runs SET seen=1 WHERE seen=0 AND status!=? AND session_id=?`,
		"card":    `UPDATE runs SET seen=1 WHERE seen=0 AND status!=? AND card_id=?`,
	}[col]
	res, err := s.db.Exec(q, RunRunning, id)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (a *App) runFinished(runID int64) {
	n, err := a.store.RunNotice(runID)
	if err != nil {
		return
	}
	b, _ := json.Marshal(n)
	a.events.Send("run", string(b))
}

func (a *App) notifyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/runs/unseen", func(w http.ResponseWriter, r *http.Request) {
		xs, err := a.store.UnseenRuns()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, xs)
	})
	seen := func(col string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			id, _ := pathID(r, "id")
			n, err := a.store.MarkRunsSeen(col, id)
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, map[string]int64{"marked": n})
		}
	}
	mux.HandleFunc("POST /api/sessions/{id}/seen", seen("session"))
	mux.HandleFunc("POST /api/cards/{id}/seen", seen("card"))
}
