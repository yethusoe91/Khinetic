package main

import (
	"net/http"
	"time"
)

type DigestChat struct {
	SessionID int64   `json:"session_id"`
	ProjectID int64   `json:"project_id"`
	CardID    *int64  `json:"card_id,omitempty"`
	Title     string  `json:"title"`
	Agent     string  `json:"agent"`
	Runs      int     `json:"runs"`
	Status    string  `json:"status"`
	Error     string  `json:"error,omitempty"`
	CostUSD   float64 `json:"cost_usd"`
	Tokens    int64   `json:"tokens"`
	EndedAt   string  `json:"ended_at"`
}

type DigestCard struct {
	ID        int64  `json:"id"`
	ProjectID int64  `json:"project_id"`
	Title     string `json:"title"`
	Kind      string `json:"kind"`
	Column    string `json:"column"`
}

type Digest struct {
	Day      string       `json:"day"`
	Prev     string       `json:"prev"`
	Next     string       `json:"next,omitempty"`
	Runs     int          `json:"runs"`
	CostUSD  float64      `json:"cost_usd"`
	Tokens   int64        `json:"tokens"`
	Chats    []DigestChat `json:"chats"`
	Failed   []DigestChat `json:"failed"`
	Done     []DigestCard `json:"done"`
	Created  []DigestCard `json:"created"`
	Waiting  []DigestCard `json:"waiting"`
	DoneN    int          `json:"done_count"`
	CreatedN int          `json:"created_count"`
	WaitingN int          `json:"waiting_count"`
	Projects []Project    `json:"projects"`
}

const digestDay = "2006-01-02"

func (s *Store) DigestChats(from, to time.Time) ([]DigestChat, error) {
	rows, err := s.db.Query(`SELECT r.session_id, r.project_id, r.card_id, COALESCE(se.title,''), r.agent, r.status, r.error, r.cost_usd, r.input_tokens+r.output_tokens+r.cache_read_tokens+r.cache_write_tokens, r.ended_at, r.side
		FROM runs r LEFT JOIN sessions se ON se.id=r.session_id
		WHERE r.started_at>=? AND r.started_at<? AND r.session_id IS NOT NULL ORDER BY r.id`,
		from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	byID := map[int64]*DigestChat{}
	var order []int64
	for rows.Next() {
		var x DigestChat
		var side bool
		if err := rows.Scan(&x.SessionID, &x.ProjectID, &x.CardID, &x.Title, &x.Agent, &x.Status, &x.Error, &x.CostUSD, &x.Tokens, &x.EndedAt, &side); err != nil {
			return nil, err
		}
		c, ok := byID[x.SessionID]
		if !ok {
			c = &DigestChat{SessionID: x.SessionID, ProjectID: x.ProjectID, CardID: x.CardID, Title: x.Title, Agent: x.Agent}
			byID[x.SessionID] = c
			order = append(order, x.SessionID)
		}
		c.CostUSD += x.CostUSD
		c.Tokens += x.Tokens
		if side {
			continue
		}
		c.Runs++
		c.Status, c.Error, c.EndedAt = x.Status, x.Error, x.EndedAt
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := []DigestChat{}
	for i := len(order) - 1; i >= 0; i-- {
		if c := byID[order[i]]; c.Runs > 0 {
			out = append(out, *c)
		}
	}
	return out, nil
}

func (s *Store) digestCards(where string, args ...any) ([]DigestCard, error) {
	rows, err := s.db.Query(`SELECT id,project_id,title,kind,col FROM cards WHERE `+where+` ORDER BY updated_at DESC, id DESC LIMIT 50`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []DigestCard{}
	for rows.Next() {
		var c DigestCard
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Title, &c.Kind, &c.Column); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) Digest(day time.Time, today time.Time) (Digest, error) {
	from := startOfDay(day)
	to := from.AddDate(0, 0, 1)
	d := Digest{Day: from.Format(digestDay), Prev: from.AddDate(0, 0, -1).Format(digestDay), Failed: []DigestChat{}}
	if to.Before(startOfDay(today).AddDate(0, 0, 1)) {
		d.Next = to.Format(digestDay)
	}
	var err error
	if d.Chats, err = s.DigestChats(from, to); err != nil {
		return d, err
	}
	for _, c := range d.Chats {
		d.Runs += c.Runs
		d.CostUSD += c.CostUSD
		d.Tokens += c.Tokens
		if c.Status == RunError {
			d.Failed = append(d.Failed, c)
		}
	}
	if u, err := s.usage(`started_at>=? AND started_at<? AND session_id IS NULL`, from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)); err == nil {
		d.CostUSD += u.CostUSD
		d.Tokens += u.Tokens()
	}
	f, t := from.UTC().Format(time.RFC3339), to.UTC().Format(time.RFC3339)
	if d.Done, err = s.digestCards(`col='done' AND done_at>=? AND done_at<?`, f, t); err != nil {
		return d, err
	}
	if d.Created, err = s.digestCards(`created_at>=? AND created_at<?`, f, t); err != nil {
		return d, err
	}
	if d.Waiting, err = s.digestCards(`col='qa'`); err != nil {
		return d, err
	}
	count := func(where string, args ...any) int {
		var n int
		_ = s.db.QueryRow(`SELECT COUNT(*) FROM cards WHERE `+where, args...).Scan(&n)
		return n
	}
	d.DoneN = count(`col='done' AND done_at>=? AND done_at<?`, f, t)
	d.CreatedN = count(`created_at>=? AND created_at<?`, f, t)
	d.WaitingN = count(`col='qa'`)
	d.Projects, err = s.Projects()
	return d, err
}

func (a *App) digest(w http.ResponseWriter, r *http.Request) {
	now := time.Now()
	day := now
	if q := r.URL.Query().Get("day"); q != "" {
		t, err := time.ParseInLocation(digestDay, q, time.Local)
		if err != nil || t.After(now) {
			http.Error(w, "day must be YYYY-MM-DD and not in the future", http.StatusBadRequest)
			return
		}
		day = t
	}
	d, err := a.store.Digest(day, now)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, d)
}
