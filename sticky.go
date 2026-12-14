package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	maxStickyText  = 500
	maxStickyLines = 10
	maxStickyItems = 200
	maxStickyPos   = 20000
	minStickyW     = 160
	maxStickyW     = 720
	minStickyH     = 110
	maxStickyH     = 900
	remindEvery    = 15 * time.Second
)

var ErrPadFull = errors.New("the notepad is full; tear off done notes first")

type StickyItem struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	RemindAt  string `json:"remind_at"`
	Reminded  bool   `json:"reminded"`
	CreatedAt string `json:"created_at"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Color     string `json:"color"`
	W         int    `json:"w"`
	H         int    `json:"h"`
}

var stickyColors = map[string]bool{"": true, "yellow": true, "pink": true, "blue": true, "green": true, "purple": true}

const stickyCols = `id,text,done,remind_at,reminded,created_at,pos_x,pos_y,color,size_w,size_h`

func scanSticky(row interface{ Scan(...any) error }) (StickyItem, error) {
	var x StickyItem
	err := row.Scan(&x.ID, &x.Text, &x.Done, &x.RemindAt, &x.Reminded, &x.CreatedAt, &x.X, &x.Y, &x.Color, &x.W, &x.H)
	return x, err
}

func (s *Store) Sticky() ([]StickyItem, error) {
	return s.stickyWhere(`SELECT ` + stickyCols + ` FROM sticky ORDER BY id`)
}

func (s *Store) stickyWhere(q string, args ...any) ([]StickyItem, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StickyItem{}
	for rows.Next() {
		x, err := scanSticky(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AddSticky(text, remindAt string) (StickyItem, error) {
	x := StickyItem{Text: text, RemindAt: remindAt, CreatedAt: now(), X: -1, Y: -1}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sticky`).Scan(&n); err != nil {
		return x, err
	}
	if n >= maxStickyItems {
		return x, ErrPadFull
	}
	res, err := s.db.Exec(`INSERT INTO sticky(text,remind_at,created_at) VALUES(?,?,?)`, x.Text, x.RemindAt, x.CreatedAt)
	if err != nil {
		return x, err
	}
	x.ID, err = res.LastInsertId()
	return x, err
}

func (s *Store) UpdateSticky(id int64, text *string, done *bool, remindAt *string) (StickyItem, error) {
	if text != nil {
		if _, err := s.db.Exec(`UPDATE sticky SET text=? WHERE id=?`, *text, id); err != nil {
			return StickyItem{}, err
		}
	}
	if done != nil {
		if _, err := s.db.Exec(`UPDATE sticky SET done=? WHERE id=?`, *done, id); err != nil {
			return StickyItem{}, err
		}
	}
	if remindAt != nil {
		if _, err := s.db.Exec(`UPDATE sticky SET remind_at=?, reminded=0 WHERE id=?`, *remindAt, id); err != nil {
			return StickyItem{}, err
		}
	}
	x, err := scanSticky(s.db.QueryRow(`SELECT `+stickyCols+` FROM sticky WHERE id=?`, id))
	if err != nil {
		return x, ErrNotFound
	}
	return x, nil
}

func (s *Store) PlaceSticky(id int64, x, y int) error {
	_, err := s.db.Exec(`UPDATE sticky SET pos_x=?, pos_y=? WHERE id=?`, x, y, id)
	return err
}

func (s *Store) ColorSticky(id int64, color string) error {
	_, err := s.db.Exec(`UPDATE sticky SET color=? WHERE id=?`, color, id)
	return err
}

func (s *Store) SizeSticky(id int64, w, h int) error {
	_, err := s.db.Exec(`UPDATE sticky SET size_w=?, size_h=? WHERE id=?`, w, h, id)
	return err
}

func stickySize(v *int, lo, hi int) int {
	if v == nil || *v <= 0 {
		return 0
	}
	return max(lo, min(*v, hi))
}

func (s *Store) TidySticky() error {
	_, err := s.db.Exec(`UPDATE sticky SET pos_x=-1, pos_y=-1`)
	return err
}

func stickyPos(x, y *int) (int, int, bool) {
	if x == nil && y == nil {
		return 0, 0, false
	}
	if x == nil || y == nil || *x < 0 || *y < 0 {
		return -1, -1, true
	}
	return min(*x, maxStickyPos), min(*y, maxStickyPos), true
}

func (s *Store) DeleteSticky(id int64) error {
	_, err := s.db.Exec(`DELETE FROM sticky WHERE id=?`, id)
	return err
}

func (s *Store) ClearSticky(all bool) error {
	_, err := s.db.Exec(`DELETE FROM sticky WHERE done=1 OR ?`, all)
	return err
}

func (s *Store) DueSticky(at time.Time) ([]StickyItem, error) {
	return s.stickyWhere(`UPDATE sticky SET reminded=1 WHERE remind_at<>'' AND remind_at<=? AND reminded=0 AND done=0 RETURNING `+stickyCols, at.UTC().Format(time.RFC3339))
}

func remindTime(raw string) (string, bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", true
	}
	t, err := time.Parse(time.RFC3339, raw)
	if err != nil || t.After(time.Now().AddDate(1, 0, 1)) {
		return "", false
	}
	return t.UTC().Format(time.RFC3339), true
}

func (a *App) notesChanged() {
	a.events.Send("notes", "{}")
}

func (a *App) remindLoop(ctx context.Context) {
	t := time.NewTicker(remindEvery)
	defer t.Stop()
	for {
		a.sendReminders(time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) sendReminders(at time.Time) {
	due, err := a.store.DueSticky(at)
	if err != nil || len(due) == 0 {
		return
	}
	for _, x := range due {
		b, _ := json.Marshal(x)
		if a.desktop != nil && a.events.Len() == 0 {
			go a.desktop("Reminder", x.Text)
		}
		a.events.Send("reminder", string(b))
	}
	a.notesChanged()
}

func stickyText(raw string) (string, bool) {
	var lines []string
	for _, l := range strings.Split(raw, "\n") {
		if l = strings.Join(strings.Fields(l), " "); l != "" {
			lines = append(lines, l)
		}
	}
	t := strings.Join(lines, "\n")
	return t, t != "" && len(lines) <= maxStickyLines && utf8.RuneCountInString(t) <= maxStickyText
}

func (a *App) stickyRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sticky", func(w http.ResponseWriter, r *http.Request) {
		xs, err := a.store.Sticky()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, xs)
	})
	mux.HandleFunc("POST /api/sticky", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Text     string `json:"text"`
			RemindAt string `json:"remind_at"`
			X        *int   `json:"x"`
			Y        *int   `json:"y"`
			Color    string `json:"color"`
		}
		err := decode(r, &in)
		text, ok := stickyText(in.Text)
		if err != nil || !ok {
			badBody(w, err, "text required, up to 500 characters")
			return
		}
		at, ok := remindTime(in.RemindAt)
		if !ok {
			bad(w, "remind_at must be an RFC 3339 time within a year")
			return
		}
		if !stickyColors[in.Color] {
			bad(w, "color must be yellow, pink, blue, green or purple")
			return
		}
		x, err := a.store.AddSticky(text, at)
		if err != nil {
			fail(w, err)
			return
		}
		if px, py, ok := stickyPos(in.X, in.Y); ok && px >= 0 {
			if err := a.store.PlaceSticky(x.ID, px, py); err != nil {
				fail(w, err)
				return
			}
			x.X, x.Y = px, py
		}
		if in.Color != "" {
			if err := a.store.ColorSticky(x.ID, in.Color); err != nil {
				fail(w, err)
				return
			}
			x.Color = in.Color
		}
		a.notesChanged()
		writeJSON(w, x)
	})
	mux.HandleFunc("PATCH /api/sticky/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Text     *string `json:"text"`
			Done     *bool   `json:"done"`
			RemindAt *string `json:"remind_at"`
			X        *int    `json:"x"`
			Y        *int    `json:"y"`
			Color    *string `json:"color"`
			W        *int    `json:"w"`
			H        *int    `json:"h"`
		}
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		if in.Text != nil {
			text, ok := stickyText(*in.Text)
			if !ok {
				bad(w, "text required, up to 500 characters")
				return
			}
			in.Text = &text
		}
		if in.RemindAt != nil {
			at, ok := remindTime(*in.RemindAt)
			if !ok {
				bad(w, "remind_at must be an RFC 3339 time within a year")
				return
			}
			in.RemindAt = &at
		}
		if in.Color != nil && !stickyColors[*in.Color] {
			bad(w, "color must be yellow, pink, blue, green or purple")
			return
		}
		if px, py, ok := stickyPos(in.X, in.Y); ok {
			if err := a.store.PlaceSticky(id, px, py); err != nil {
				fail(w, err)
				return
			}
		}
		if in.Color != nil {
			if err := a.store.ColorSticky(id, *in.Color); err != nil {
				fail(w, err)
				return
			}
		}
		if in.W != nil || in.H != nil {
			if err := a.store.SizeSticky(id, stickySize(in.W, minStickyW, maxStickyW), stickySize(in.H, minStickyH, maxStickyH)); err != nil {
				fail(w, err)
				return
			}
		}
		x, err := a.store.UpdateSticky(id, in.Text, in.Done, in.RemindAt)
		if err != nil {
			fail(w, err)
			return
		}
		a.notesChanged()
		writeJSON(w, x)
	})
	mux.HandleFunc("DELETE /api/sticky/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if err := a.store.DeleteSticky(id); err != nil {
			fail(w, err)
			return
		}
		a.notesChanged()
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/sticky/tidy", func(w http.ResponseWriter, r *http.Request) {
		if err := a.store.TidySticky(); err != nil {
			fail(w, err)
			return
		}
		a.notesChanged()
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("POST /api/sticky/clear", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			All bool `json:"all"`
		}
		if r.ContentLength != 0 {
			if err := decode(r, &in); err != nil {
				badBody(w, err, "bad json")
				return
			}
		}
		if err := a.store.ClearSticky(in.All); err != nil {
			fail(w, err)
			return
		}
		a.notesChanged()
		writeJSON(w, map[string]bool{"ok": true})
	})
}
