package main

import (
	"net/http"
	"slices"
	"sort"
	"strconv"
	"time"
)

type MetricsDay struct {
	Day     string  `json:"day"`
	Runs    int     `json:"runs"`
	Failed  int     `json:"failed"`
	CostUSD float64 `json:"cost_usd"`
	Tokens  int64   `json:"tokens"`
	Done    int     `json:"done"`
}

type MetricsGroup struct {
	Key       string  `json:"key"`
	ProjectID int64   `json:"project_id,omitempty"`
	Name      string  `json:"name"`
	Runs      int     `json:"runs"`
	Failed    int     `json:"failed"`
	CostUSD   float64 `json:"cost_usd"`
	Tokens    int64   `json:"tokens"`
	Done      int     `json:"done"`
}

type Metrics struct {
	Days          int            `json:"days"`
	ProjectID     int64          `json:"project_id,omitempty"`
	GeneratedAt   string         `json:"generated_at"`
	Runs          int            `json:"runs"`
	OK            int            `json:"ok"`
	Failed        int            `json:"failed"`
	Stopped       int            `json:"stopped"`
	SuccessRate   *float64       `json:"success_rate"`
	CostUSD       float64        `json:"cost_usd"`
	CostPerWeek   float64        `json:"cost_per_week"`
	TokensPerWeek int64          `json:"tokens_per_week"`
	InputTokens   int64          `json:"input_tokens"`
	OutputTokens  int64          `json:"output_tokens"`
	Done          int            `json:"done"`
	CycleP50Hours *float64       `json:"cycle_p50_hours"`
	CycleCount    int            `json:"cycle_count"`
	Daily         []MetricsDay   `json:"daily"`
	ByAgent       []MetricsGroup `json:"by_agent"`
	ByProject     []MetricsGroup `json:"by_project"`
	WIP           map[string]int `json:"wip"`
}

var metricsWindows = []int{7, 30, 90}

func (s *Store) Metrics(days int, projectID int64, now time.Time) (Metrics, error) {
	m := Metrics{Days: days, ProjectID: projectID, GeneratedAt: now.UTC().Format(time.RFC3339), WIP: map[string]int{}}
	from := startOfDay(now).AddDate(0, 0, 1-days)
	since := from.UTC().Format(time.RFC3339)
	idx := map[string]int{}
	for i := range days {
		d := from.AddDate(0, 0, i).Format(digestDay)
		idx[d] = i
		m.Daily = append(m.Daily, MetricsDay{Day: d})
	}
	dayOf := func(ts string) (int, bool) {
		t, err := time.Parse(time.RFC3339, ts)
		if err != nil {
			return 0, false
		}
		i, ok := idx[t.Local().Format(digestDay)]
		return i, ok
	}
	names := map[int64]string{}
	ps, err := s.Projects()
	if err != nil {
		return m, err
	}
	for _, p := range ps {
		names[p.ID] = p.Name
	}
	scope, args := "", []any{since}
	if projectID > 0 {
		scope, args = " AND project_id=?", append(args, projectID)
	}
	agents, projects := map[string]*MetricsGroup{}, map[int64]*MetricsGroup{}
	project := func(id int64) *MetricsGroup {
		g, ok := projects[id]
		if !ok {
			g = &MetricsGroup{Key: strconv.FormatInt(id, 10), ProjectID: id, Name: names[id]}
			projects[id] = g
		}
		return g
	}
	rows, err := s.db.Query(`SELECT project_id, agent, status, side, cost_usd, input_tokens+cache_read_tokens+cache_write_tokens, output_tokens, started_at
		FROM runs WHERE started_at>=?`+scope, args...)
	if err != nil {
		return m, err
	}
	defer rows.Close()
	for rows.Next() {
		var (
			pid           int64
			agent, st, at string
			side          bool
			cost          float64
			inTok, outTok int64
		)
		if err := rows.Scan(&pid, &agent, &st, &side, &cost, &inTok, &outTok, &at); err != nil {
			return m, err
		}
		a, ok := agents[agent]
		if !ok {
			a = &MetricsGroup{Key: agent, Name: agent}
			agents[agent] = a
		}
		p := project(pid)
		m.CostUSD += cost
		m.InputTokens += inTok
		m.OutputTokens += outTok
		for _, g := range []*MetricsGroup{a, p} {
			g.CostUSD += cost
			g.Tokens += inTok + outTok
		}
		i, inWindow := dayOf(at)
		if inWindow {
			m.Daily[i].CostUSD += cost
			m.Daily[i].Tokens += inTok + outTok
		}
		if side || st == RunRunning {
			continue
		}
		m.Runs++
		a.Runs++
		p.Runs++
		if inWindow {
			m.Daily[i].Runs++
		}
		switch st {
		case RunOK:
			m.OK++
		case RunStopped:
			m.Stopped++
		case RunError:
			m.Failed++
			a.Failed++
			p.Failed++
			if inWindow {
				m.Daily[i].Failed++
			}
		}
	}
	if err := rows.Err(); err != nil {
		return m, err
	}
	if n := m.OK + m.Failed; n > 0 {
		r := float64(m.OK) / float64(n)
		m.SuccessRate = &r
	}
	m.CostPerWeek = m.CostUSD / float64(days) * 7
	m.TokensPerWeek = (m.InputTokens + m.OutputTokens) * 7 / int64(days)

	cards, err := s.db.Query(`SELECT project_id, col, created_at, done_at FROM cards WHERE (col<>'done' OR done_at>=?)`+scope, args...)
	if err != nil {
		return m, err
	}
	defer cards.Close()
	var cycles []float64
	for cards.Next() {
		var pid int64
		var col, created, done string
		if err := cards.Scan(&pid, &col, &created, &done); err != nil {
			return m, err
		}
		if col != "done" {
			m.WIP[col]++
			continue
		}
		m.Done++
		project(pid).Done++
		if i, ok := dayOf(done); ok {
			m.Daily[i].Done++
		}
		c, err1 := time.Parse(time.RFC3339, created)
		d, err2 := time.Parse(time.RFC3339, done)
		if err1 == nil && err2 == nil && !d.Before(c) {
			cycles = append(cycles, d.Sub(c).Hours())
		}
	}
	if err := cards.Err(); err != nil {
		return m, err
	}
	if m.CycleCount = len(cycles); m.CycleCount > 0 {
		slices.Sort(cycles)
		p50 := cycles[(len(cycles)-1)/2]
		if len(cycles)%2 == 0 {
			p50 = (cycles[len(cycles)/2-1] + cycles[len(cycles)/2]) / 2
		}
		m.CycleP50Hours = &p50
	}
	m.ByAgent = sortGroups(agents)
	m.ByProject = sortGroups(projects)
	return m, nil
}

func sortGroups[K comparable](in map[K]*MetricsGroup) []MetricsGroup {
	out := []MetricsGroup{}
	for _, g := range in {
		if g.Runs > 0 || g.CostUSD > 0 || g.Tokens > 0 || g.Done > 0 {
			out = append(out, *g)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Tokens != out[j].Tokens {
			return out[i].Tokens > out[j].Tokens
		}
		if out[i].CostUSD != out[j].CostUSD {
			return out[i].CostUSD > out[j].CostUSD
		}
		if out[i].Runs != out[j].Runs {
			return out[i].Runs > out[j].Runs
		}
		return out[i].Key < out[j].Key
	})
	return out
}

func (a *App) metrics(w http.ResponseWriter, r *http.Request) {
	days := 30
	if q := r.URL.Query().Get("days"); q != "" {
		n, err := strconv.Atoi(q)
		if err != nil || !slices.Contains(metricsWindows, n) {
			http.Error(w, "days must be 7, 30 or 90", http.StatusBadRequest)
			return
		}
		days = n
	}
	var pid int64
	if q := r.URL.Query().Get("project"); q != "" {
		n, err := strconv.ParseInt(q, 10, 64)
		if err != nil || n <= 0 {
			http.Error(w, "bad project", http.StatusBadRequest)
			return
		}
		if _, err := a.store.Project(n); err != nil {
			fail(w, err)
			return
		}
		pid = n
	}
	m, err := a.store.Metrics(days, pid, time.Now())
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, m)
}
