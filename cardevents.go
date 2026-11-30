package main

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

const cardEventsSchema = `
CREATE TABLE IF NOT EXISTS card_events (
  id INTEGER PRIMARY KEY,
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  kind TEXT NOT NULL,
  actor TEXT NOT NULL DEFAULT '',
  detail TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_card_events ON card_events(card_id, id);
`

const maxEventDetail = 2000

type CardEvent struct {
	ID        int64  `json:"id"`
	Kind      string `json:"kind"`
	Actor     string `json:"actor"`
	Detail    string `json:"detail"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) LogCard(cardID int64, kind, actor, detail string) {
	if actor == "" {
		return
	}
	if r := []rune(detail); len(r) > maxEventDetail {
		detail = string(r[:maxEventDetail]) + "…"
	}
	_, _ = s.db.Exec(`INSERT INTO card_events(card_id,kind,actor,detail,created_at) VALUES(?,?,?,?,?)`, cardID, kind, actor, detail, now())
}

func (s *Store) CardEvents(cardID int64) ([]CardEvent, error) {
	rows, err := s.db.Query(`SELECT id,kind,actor,detail,created_at FROM card_events WHERE card_id=? ORDER BY id`, cardID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []CardEvent{}
	for rows.Next() {
		var e CardEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.Actor, &e.Detail, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func idsText(ids []int64) string {
	parts := make([]string, len(ids))
	for i, id := range ids {
		parts[i] = "#" + strconv.FormatInt(id, 10)
	}
	return strings.Join(parts, ", ")
}

func sameIDs(a, b []int64) bool {
	x, y := slices.Clone(a), slices.Clone(b)
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

func (s *Store) logChanges(old, saved Card, created, depsGiven bool, by string) {
	if by == "" {
		return
	}
	if created {
		detail := ""
		if saved.Column != "todo" {
			detail = saved.Column
		}
		s.LogCard(saved.ID, "created", by, detail)
		if len(saved.WaitsFor) > 0 {
			s.LogCard(saved.ID, "waits", by, idsText(saved.WaitsFor))
		}
		return
	}
	if old.Column != saved.Column {
		s.LogCard(saved.ID, "moved", by, old.Column+">"+saved.Column)
	}
	var fields []string
	for _, f := range []struct {
		name    string
		changed bool
	}{
		{"title", old.Title != saved.Title},
		{"details", old.Body != saved.Body},
		{"kind", old.Kind != saved.Kind},
		{"agent", old.RunAgent != saved.RunAgent},
	} {
		if f.changed {
			fields = append(fields, f.name)
		}
	}
	if len(fields) > 0 {
		s.LogCard(saved.ID, "edited", by, strings.Join(fields, ", "))
	}
	if old.Priority != saved.Priority {
		s.LogCard(saved.ID, "priority", by, old.Priority+">"+saved.Priority)
	}
	if depsGiven && !sameIDs(old.WaitsFor, saved.WaitsFor) {
		s.LogCard(saved.ID, "waits", by, idsText(saved.WaitsFor))
	}
}

func (a *App) mcpActor(sid int64) string {
	if sid != 0 {
		if s, err := a.store.Session(sid); err == nil && s.Agent != "" {
			return s.Agent
		}
	}
	return "agent"
}

func (a *App) cardActivityRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/cards/{id}/activity", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		c, err := a.store.Card(id)
		if err != nil {
			fail(w, err)
			return
		}
		events, err := a.store.CardEvents(id)
		if err != nil {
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
		writeJSON(w, map[string]any{"card": c, "events": events, "runs": runs, "usage": total})
	})
}

const (
	maxHistoryLines = 30
	maxHistoryError = 300
)

type historyLine struct {
	at   string
	text string
}

func eventText(e CardEvent) string {
	who := e.Actor
	from, to, _ := strings.Cut(e.Detail, ">")
	switch e.Kind {
	case "created":
		if e.Detail != "" {
			return who + " created it in " + e.Detail
		}
		return who + " created it"
	case "moved":
		return who + " moved it " + from + " → " + to
	case "edited":
		return who + " edited " + e.Detail
	case "priority":
		return who + " set priority " + from + " → " + to
	case "waits":
		if e.Detail == "" {
			return who + " cleared what it waits for"
		}
		return who + " set it to wait for " + e.Detail
	case "approved":
		return who + " approved it"
	case "sent_back":
		return who + " sent it back: " + strings.Join(strings.Fields(e.Detail), " ")
	}
	return who + " " + e.Kind
}

func (s *Store) historyText(cardID int64) string {
	events, err := s.CardEvents(cardID)
	if err != nil {
		return ""
	}
	runs, err := s.CardRuns(cardID)
	if err != nil {
		return ""
	}
	lines := make([]historyLine, 0, len(events)+len(runs))
	for _, e := range events {
		lines = append(lines, historyLine{e.CreatedAt, eventText(e)})
	}
	for _, r := range runs {
		t := fmt.Sprintf("%s ran it: %s", r.Agent, r.Status)
		if r.Status != RunRunning {
			t += fmt.Sprintf(", $%.2f", r.CostUSD)
		}
		if r.Error != "" {
			msg := strings.Join(strings.Fields(r.Error), " ")
			if rs := []rune(msg); len(rs) > maxHistoryError {
				msg = string(rs[:maxHistoryError]) + "…"
			}
			t += " (" + msg + ")"
		}
		lines = append(lines, historyLine{r.StartedAt, t})
	}
	if len(lines) == 0 {
		return ""
	}
	slices.SortStableFunc(lines, func(a, b historyLine) int { return strings.Compare(a.at, b.at) })
	var b strings.Builder
	b.WriteString("\n\nHistory (oldest first):\n")
	if len(lines) > maxHistoryLines {
		fmt.Fprintf(&b, "(%d older entries)\n", len(lines)-maxHistoryLines)
		lines = lines[len(lines)-maxHistoryLines:]
	}
	for _, l := range lines {
		at := l.at
		if t, err := time.Parse(time.RFC3339, l.at); err == nil {
			at = t.Local().Format("2006-01-02 15:04")
		}
		fmt.Fprintf(&b, "- %s %s\n", at, l.text)
	}
	return b.String()
}
