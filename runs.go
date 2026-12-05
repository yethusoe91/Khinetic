package main

import (
	"net/http"
	"time"
)

const runsSchema = `
CREATE TABLE IF NOT EXISTS runs (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL,
  card_id INTEGER REFERENCES cards(id) ON DELETE SET NULL,
  agent TEXT NOT NULL DEFAULT '',
  status TEXT NOT NULL DEFAULT 'running',
  error TEXT NOT NULL DEFAULT '',
  cost_usd REAL NOT NULL DEFAULT 0,
  input_tokens INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  cache_read_tokens INTEGER NOT NULL DEFAULT 0,
  cache_write_tokens INTEGER NOT NULL DEFAULT 0,
  turns INTEGER NOT NULL DEFAULT 0,
  started_at TEXT NOT NULL,
  ended_at TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_runs_project ON runs(project_id, started_at);
CREATE INDEX IF NOT EXISTS idx_runs_session ON runs(session_id);
CREATE INDEX IF NOT EXISTS idx_runs_card ON runs(card_id, started_at);
`

const (
	RunRunning = "running"
	RunOK      = "ok"
	RunError   = "error"
	RunStopped = "stopped"
)

type AgentRun struct {
	ID           int64   `json:"id"`
	ProjectID    int64   `json:"project_id"`
	SessionID    *int64  `json:"session_id"`
	CardID       *int64  `json:"card_id"`
	Agent        string  `json:"agent"`
	Status       string  `json:"status"`
	Error        string  `json:"error,omitempty"`
	CostUSD      float64 `json:"cost_usd"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CacheRead    int64   `json:"cache_read_tokens"`
	CacheWrite   int64   `json:"cache_write_tokens"`
	Turns        int     `json:"turns"`
	StartedAt    string  `json:"started_at"`
	EndedAt      string  `json:"ended_at,omitempty"`
}

type RunUsage struct {
	CostUSD      float64 `json:"cost_usd"`
	InputTokens  int64   `json:"input_tokens"`
	OutputTokens int64   `json:"output_tokens"`
	CacheRead    int64   `json:"cache_read_tokens"`
	CacheWrite   int64   `json:"cache_write_tokens"`
	Turns        int     `json:"turns"`
}

func (u RunUsage) Tokens() int64 {
	return u.InputTokens + u.OutputTokens + u.CacheRead + u.CacheWrite
}

type Usage struct {
	Runs int `json:"runs"`
	RunUsage
}

func (s *Store) StartRun(sess Session) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO runs(project_id,session_id,card_id,agent,status,started_at) VALUES(?,?,?,?,?,?)`,
		sess.ProjectID, sess.ID, sess.CardID, sess.Agent, RunRunning, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) StartSideRun(sess Session) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO runs(project_id,session_id,card_id,agent,status,started_at,side,seen) VALUES(?,?,?,?,?,?,1,1)`,
		sess.ProjectID, sess.ID, sess.CardID, sess.Agent, RunRunning, now())
	if err != nil {
		return 0, err
	}
	return res.LastInsertId()
}

func (s *Store) FinishRun(id int64, status, errMsg string, u RunUsage) error {
	_, err := s.db.Exec(`UPDATE runs SET status=?,error=?,cost_usd=?,input_tokens=?,output_tokens=?,cache_read_tokens=?,cache_write_tokens=?,turns=?,ended_at=? WHERE id=?`,
		status, errMsg, u.CostUSD, u.InputTokens, u.OutputTokens, u.CacheRead, u.CacheWrite, u.Turns, now(), id)
	return err
}

func (s *Store) interruptRuns() error {
	_, err := s.db.Exec(`UPDATE runs SET status=?,error='Khinetic stopped before this run finished',ended_at=? WHERE status=?`, RunError, now(), RunRunning)
	return err
}

const runCols = `id,project_id,session_id,card_id,agent,status,error,cost_usd,input_tokens,output_tokens,cache_read_tokens,cache_write_tokens,turns,started_at,ended_at`

func (s *Store) CardRuns(cardID int64) ([]AgentRun, error) {
	rows, err := s.db.Query(`SELECT `+runCols+` FROM runs WHERE card_id=? AND side=0 ORDER BY id DESC LIMIT 50`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []AgentRun{}
	for rows.Next() {
		var x AgentRun
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.SessionID, &x.CardID, &x.Agent, &x.Status, &x.Error, &x.CostUSD,
			&x.InputTokens, &x.OutputTokens, &x.CacheRead, &x.CacheWrite, &x.Turns, &x.StartedAt, &x.EndedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) LastRunStatus(sessionID int64) string {
	var st string
	_ = s.db.QueryRow(`SELECT status FROM runs WHERE session_id=? AND side=0 ORDER BY id DESC LIMIT 1`, sessionID).Scan(&st)
	return st
}

func (s *Store) usage(where string, args ...any) (Usage, error) {
	var u Usage
	err := s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(cost_usd),0),COALESCE(SUM(input_tokens),0),COALESCE(SUM(output_tokens),0),
		COALESCE(SUM(cache_read_tokens),0),COALESCE(SUM(cache_write_tokens),0),COALESCE(SUM(turns),0) FROM runs WHERE `+where, args...).
		Scan(&u.Runs, &u.CostUSD, &u.InputTokens, &u.OutputTokens, &u.CacheRead, &u.CacheWrite, &u.Turns)
	return u, err
}

func (s *Store) SessionUsage(sessionID int64) (Usage, error) {
	return s.usage(`session_id=?`, sessionID)
}

func (s *Store) CardUsage(cardID int64) (Usage, error) {
	return s.usage(`card_id=?`, cardID)
}

func (s *Store) ProjectUsage(projectID int64, since time.Time) (Usage, error) {
	return s.usage(`project_id=? AND started_at>=?`, projectID, since.UTC().Format(time.RFC3339))
}

type ProjectUsageReport struct {
	Today Usage      `json:"today"`
	Week  Usage      `json:"week"`
	Total Usage      `json:"total"`
	Days  []DaySpend `json:"days"`
}

type DaySpend struct {
	Day         string  `json:"day"`
	ChatUSD     float64 `json:"chat_usd"`
	SchedUSD    float64 `json:"sched_usd"`
	ChatTokens  int64   `json:"chat_tokens"`
	SchedTokens int64   `json:"sched_tokens"`
	Runs        int     `json:"runs"`
	SchedRuns   int     `json:"sched_runs"`
}

const spendDays = 7

const runTokensSQL = `input_tokens+output_tokens+cache_read_tokens+cache_write_tokens`

func (s *Store) projectDaySpend(projectID int64, at time.Time) ([]DaySpend, error) {
	first := startOfDay(at).AddDate(0, 0, -(spendDays - 1))
	days := make([]DaySpend, spendDays)
	index := map[string]int{}
	for i := range days {
		d := first.AddDate(0, 0, i).Format("2006-01-02")
		days[i].Day = d
		index[d] = i
	}
	since := first.UTC().Format(time.RFC3339)
	add := func(q string, fn func(*DaySpend, float64, int64)) error {
		rows, err := s.db.Query(q, projectID, since)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var ts string
			var cost float64
			var tok int64
			if err := rows.Scan(&ts, &cost, &tok); err != nil {
				return err
			}
			t, err := time.Parse(time.RFC3339, ts)
			if err != nil {
				continue
			}
			if i, ok := index[t.In(at.Location()).Format("2006-01-02")]; ok {
				fn(&days[i], cost, tok)
			}
		}
		return rows.Err()
	}
	if err := add(`SELECT started_at, cost_usd, `+runTokensSQL+` FROM runs WHERE project_id=? AND started_at>=?`, func(d *DaySpend, c float64, t int64) { d.ChatUSD += c; d.ChatTokens += t; d.Runs++ }); err != nil {
		return nil, err
	}
	if err := add(`SELECT sr.fired_at, sr.cost_usd, sr.tokens FROM schedule_runs sr JOIN schedules sc ON sc.id=sr.schedule_id WHERE sc.project_id=? AND sr.fired_at>=? AND sr.status='ran'`, func(d *DaySpend, c float64, t int64) { d.SchedUSD += c; d.SchedTokens += t; d.SchedRuns++ }); err != nil {
		return nil, err
	}
	for i := range days {
		days[i].ChatUSD = max(0, days[i].ChatUSD-days[i].SchedUSD)
		days[i].ChatTokens = max(0, days[i].ChatTokens-days[i].SchedTokens)
		days[i].Runs = max(0, days[i].Runs-days[i].SchedRuns)
	}
	return days, nil
}

func startOfDay(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}

func (s *Store) ProjectUsageReport(projectID int64, at time.Time) (ProjectUsageReport, error) {
	var r ProjectUsageReport
	var err error
	day := startOfDay(at)
	if r.Today, err = s.ProjectUsage(projectID, day); err != nil {
		return r, err
	}
	if r.Week, err = s.ProjectUsage(projectID, day.AddDate(0, 0, -6)); err != nil {
		return r, err
	}
	if r.Total, err = s.ProjectUsage(projectID, time.Time{}); err != nil {
		return r, err
	}
	r.Days, err = s.projectDaySpend(projectID, at)
	return r, err
}

func (a *App) runRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cards/{id}/runs", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if _, err := a.store.Card(id); err != nil {
			fail(w, err)
			return
		}
		runs, err := a.store.CardRuns(id)
		if err != nil {
			fail(w, err)
			return
		}
		total, err := a.store.CardUsage(id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"runs": runs, "usage": total})
	})
	mux.HandleFunc("GET /api/projects/{id}/usage", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if _, err := a.store.Project(id); err != nil {
			fail(w, err)
			return
		}
		rep, err := a.store.ProjectUsageReport(id, time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, rep)
	})
}
