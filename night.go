package main

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	quietFrom = 20
	nightEnds = 8
)

func inQuietHours(t time.Time) bool {
	h := t.In(time.Local).Hour()
	return h >= quietFrom || h < nightEnds
}

type NightDigest struct {
	Ran      int      `json:"ran"`
	Failed   int      `json:"failed"`
	Skipped  int      `json:"skipped"`
	CostUSD  float64  `json:"cost_usd"`
	Tokens   int64    `json:"tokens"`
	Projects []string `json:"projects"`
	From     string   `json:"from"`
	To       string   `json:"to"`
}

func tokenText(n int64) string {
	switch {
	case n >= 1_000_000:
		return fmt.Sprintf("%.1fM", float64(n)/1e6)
	case n >= 1_000:
		return fmt.Sprintf("%dk", (n+500)/1000)
	}
	return fmt.Sprint(n)
}

func (d NightDigest) total() int { return d.Ran + d.Failed + d.Skipped }

func (d NightDigest) text() (string, string) {
	n := d.total()
	title := fmt.Sprintf("Overnight: %d scheduled run", n)
	if n != 1 {
		title += "s"
	}
	parts := []string{}
	for _, x := range []struct {
		n    int
		word string
	}{{d.Ran, "ran"}, {d.Failed, "failed"}, {d.Skipped, "skipped"}} {
		if x.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", x.n, x.word))
		}
	}
	if d.Tokens > 0 {
		parts = append(parts, tokenText(d.Tokens)+" tokens")
	}
	if len(d.Projects) > 0 {
		parts = append(parts, strings.Join(d.Projects, ", "))
	}
	return title, strings.Join(parts, " · ")
}

func (s *Store) nightDigest(from, to time.Time) (NightDigest, error) {
	d := NightDigest{From: from.UTC().Format(time.RFC3339), To: to.UTC().Format(time.RFC3339), Projects: []string{}}
	rows, err := s.db.Query(`SELECT sr.status, sr.cost_usd, sr.tokens, p.name FROM schedule_runs sr
		JOIN schedules sc ON sc.id=sr.schedule_id JOIN projects p ON p.id=sc.project_id
		WHERE sr.fired_at>=? AND sr.fired_at<? AND sr.status<>?`, d.From, d.To, SchedRunning)
	if err != nil {
		return d, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	for rows.Next() {
		var status, name string
		var cost float64
		var tok int64
		if err := rows.Scan(&status, &cost, &tok, &name); err != nil {
			return d, err
		}
		switch status {
		case SchedRan:
			d.Ran++
		case SchedFailed:
			d.Failed++
		default:
			d.Skipped++
		}
		d.CostUSD += cost
		d.Tokens += tok
		if !seen[name] {
			seen[name] = true
			d.Projects = append(d.Projects, name)
		}
	}
	sort.Strings(d.Projects)
	return d, rows.Err()
}

type nightNotes struct {
	mu   sync.Mutex
	last time.Time
}

func (a *App) maybeNightDigest(nn *nightNotes, at time.Time) {
	local := at.In(time.Local)
	mark := time.Date(local.Year(), local.Month(), local.Day(), nightEnds, 0, 0, 0, time.Local)
	nn.mu.Lock()
	if local.Before(mark) || !nn.last.Before(mark) {
		nn.mu.Unlock()
		return
	}
	nn.last = local
	nn.mu.Unlock()
	from := time.Date(local.Year(), local.Month(), local.Day()-1, quietFrom, 0, 0, 0, time.Local)
	d, err := a.store.nightDigest(from, mark)
	if err != nil || d.total() == 0 {
		return
	}
	if a.desktop != nil {
		title, body := d.text()
		go a.desktop(title, body)
	}
	b, _ := json.Marshal(d)
	a.events.Send("digest", string(b))
}

func scheduledSession(sessionID *int64) bool {
	if sessionID == nil {
		return false
	}
	found := false
	schedBusy.Range(func(_, v any) bool {
		if v.(*atomic.Int64).Load() == *sessionID {
			found = true
			return false
		}
		return true
	})
	return found
}
