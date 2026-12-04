package main

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"time"
)

const (
	StatusIdle    = "idle"
	StatusWorking = "working"
	StatusWaiting = "waiting"
	StatusDone    = "done"
	statusListMax = 6
)

type statusRun struct {
	SessionID *int64 `json:"session_id"`
	CardID    *int64 `json:"card_id"`
	ProjectID int64  `json:"project_id"`
	Project   string `json:"project"`
	Title     string `json:"title"`
	Agent     string `json:"agent"`
	Activity  string `json:"activity,omitempty"`
	Seconds   int    `json:"seconds,omitempty"`
}

type statusCard struct {
	CardID    int64  `json:"card_id"`
	ProjectID int64  `json:"project_id"`
	Project   string `json:"project"`
	Title     string `json:"title"`
}

type appStatus struct {
	State    string       `json:"state"`
	Working  []statusRun  `json:"working"`
	Review   []statusCard `json:"review"`
	Failed   []statusRun  `json:"failed"`
	Finished []statusRun  `json:"finished"`
	Notes    []StickyItem `json:"notes"`
}

func (s *Store) ReviewCards(limit int) ([]statusCard, error) {
	rows, err := s.db.Query(`SELECT c.id,c.project_id,p.name,c.title FROM cards c JOIN projects p ON p.id=c.project_id WHERE c.col='qa' ORDER BY c.updated_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []statusCard{}
	for rows.Next() {
		var c statusCard
		if err := rows.Scan(&c.CardID, &c.ProjectID, &c.Project, &c.Title); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func runTitle(n RunNotice) string {
	if n.CardID != nil && n.CardTitle != "" {
		return n.CardTitle
	}
	return n.SessionTitle
}

func (a *App) status() (appStatus, error) {
	st := appStatus{Working: []statusRun{}, Failed: []statusRun{}, Finished: []statusRun{}, Notes: []StickyItem{}}
	names := map[int64]string{}
	if ps, err := a.store.Projects(); err == nil {
		for _, p := range ps {
			names[p.ID] = p.Name
		}
	}
	active := a.runner.Active()
	sort.Slice(active, func(i, j int) bool { return active[i].StartedAt.Before(active[j].StartedAt) })
	for _, r := range active {
		s, err := a.store.Session(r.SessionID)
		if err != nil {
			continue
		}
		id := s.ID
		st.Working = append(st.Working, statusRun{SessionID: &id, CardID: s.CardID, ProjectID: s.ProjectID, Project: names[s.ProjectID], Title: s.Title, Agent: s.Agent, Activity: r.Activity, Seconds: int(time.Since(r.StartedAt).Seconds())})
	}
	review, err := a.store.ReviewCards(statusListMax)
	if err != nil {
		return st, err
	}
	st.Review = review
	unseen, err := a.store.UnseenRuns()
	if err != nil {
		return st, err
	}
	shown := map[string]bool{}
	for _, n := range unseen {
		key := ""
		switch {
		case n.CardID != nil:
			key = fmt.Sprintf("c%d", *n.CardID)
		case n.SessionID != nil:
			key = fmt.Sprintf("s%d", *n.SessionID)
		default:
			key = fmt.Sprintf("r%d", n.ID)
		}
		if shown[key] {
			continue
		}
		shown[key] = true
		r := statusRun{SessionID: n.SessionID, CardID: n.CardID, ProjectID: n.ProjectID, Project: n.ProjectName, Title: runTitle(n), Agent: n.Agent}
		switch {
		case n.Status == RunError && len(st.Failed) < statusListMax:
			st.Failed = append(st.Failed, r)
		case n.Status == RunOK && len(st.Finished) < statusListMax:
			st.Finished = append(st.Finished, r)
		}
	}
	notes, err := a.store.Sticky()
	if err != nil {
		return st, err
	}
	for _, x := range notes {
		if !x.Done {
			st.Notes = append(st.Notes, x)
		}
	}
	switch {
	case len(st.Working) > 0:
		st.State = StatusWorking
	case len(st.Review) > 0 || len(st.Failed) > 0:
		st.State = StatusWaiting
	case len(st.Finished) > 0:
		st.State = StatusDone
	default:
		st.State = StatusIdle
	}
	return st, nil
}

func (a *App) statusLoop(ctx context.Context) {
	t := time.NewTicker(2 * time.Second)
	defer t.Stop()
	last := ""
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if a.events.Len() == 0 {
			continue
		}
		st, err := a.status()
		if err != nil || st.State == last {
			continue
		}
		last = st.State
		a.events.Send("status", fmt.Sprintf(`{"state":%q}`, st.State))
	}
}

func (a *App) statusRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/status", func(w http.ResponseWriter, r *http.Request) {
		st, err := a.status()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, st)
	})
}
