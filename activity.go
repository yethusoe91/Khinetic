package main

import (
	"net/http"
	"sort"
	"strconv"
)

const maxActivity = 50

type Activity struct {
	Type      string  `json:"type"`
	At        string  `json:"at"`
	Kind      string  `json:"kind"`
	Actor     string  `json:"actor"`
	Detail    string  `json:"detail"`
	CardID    *int64  `json:"card_id"`
	CardTitle string  `json:"card_title"`
	SessionID *int64  `json:"session_id"`
	Title     string  `json:"title"`
	CostUSD   float64 `json:"cost_usd"`
	Tokens    int64   `json:"tokens"`
}

func (s *Store) ProjectActivity(projectID int64, limit int) ([]Activity, error) {
	out := []Activity{}
	collect := func(q string, scan func(rows interface{ Scan(...any) error }) (Activity, error)) error {
		rows, err := s.db.Query(q, projectID, limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			x, err := scan(rows)
			if err != nil {
				return err
			}
			out = append(out, x)
		}
		return rows.Err()
	}
	err := collect(`SELECT e.kind,e.actor,e.detail,e.created_at,c.id,c.title FROM card_events e JOIN cards c ON c.id=e.card_id WHERE c.project_id=? ORDER BY e.id DESC LIMIT ?`,
		func(r interface{ Scan(...any) error }) (Activity, error) {
			x := Activity{Type: "card"}
			var id int64
			err := r.Scan(&x.Kind, &x.Actor, &x.Detail, &x.At, &id, &x.CardTitle)
			x.CardID = &id
			return x, err
		})
	if err != nil {
		return nil, err
	}
	err = collect(`SELECT r.agent,r.status,r.cost_usd,r.input_tokens+r.output_tokens+r.cache_read_tokens+r.cache_write_tokens,COALESCE(NULLIF(r.ended_at,''),r.started_at),r.session_id,COALESCE(s.title,''),r.card_id,COALESCE(c.title,'')
		FROM runs r LEFT JOIN sessions s ON s.id=r.session_id LEFT JOIN cards c ON c.id=r.card_id
		WHERE r.project_id=? AND r.status<>'running' AND r.side=0 ORDER BY r.id DESC LIMIT ?`,
		func(r interface{ Scan(...any) error }) (Activity, error) {
			x := Activity{Type: "run"}
			err := r.Scan(&x.Actor, &x.Kind, &x.CostUSD, &x.Tokens, &x.At, &x.SessionID, &x.Title, &x.CardID, &x.CardTitle)
			return x, err
		})
	if err != nil {
		return nil, err
	}
	err = collect(`SELECT sr.status,sr.error,sr.fired_at,sr.session_id,sc.title FROM schedule_runs sr JOIN schedules sc ON sc.id=sr.schedule_id
		WHERE sc.project_id=? AND sr.status IN ('missed','skipped','failed') ORDER BY sr.id DESC LIMIT ?`,
		func(r interface{ Scan(...any) error }) (Activity, error) {
			x := Activity{Type: "schedule"}
			err := r.Scan(&x.Kind, &x.Detail, &x.At, &x.SessionID, &x.Title)
			return x, err
		})
	if err != nil {
		return nil, err
	}
	rank := map[string]int{"schedule": 0, "run": 1, "card": 2}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].At != out[j].At {
			return out[i].At > out[j].At
		}
		return rank[out[i].Type] < rank[out[j].Type]
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (a *App) activityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/projects/{id}/activity", func(w http.ResponseWriter, r *http.Request) {
		pid, _ := pathID(r, "id")
		if _, err := a.store.Project(pid); err != nil {
			fail(w, err)
			return
		}
		limit := 15
		if n, err := strconv.Atoi(r.URL.Query().Get("limit")); err == nil && n > 0 {
			limit = min(n, maxActivity)
		}
		xs, err := a.store.ProjectActivity(pid, limit)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, xs)
	})
}
