package main

import (
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	maxStickyText  = 500
	maxStickyLines = 10
	maxStickyItems = 200
)

type StickyItem struct {
	ID        int64  `json:"id"`
	Text      string `json:"text"`
	Done      bool   `json:"done"`
	CreatedAt string `json:"created_at"`
}

func (s *Store) Sticky() ([]StickyItem, error) {
	rows, err := s.db.Query(`SELECT id,text,done,created_at FROM sticky ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []StickyItem{}
	for rows.Next() {
		var x StickyItem
		if err := rows.Scan(&x.ID, &x.Text, &x.Done, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AddSticky(text string) (StickyItem, error) {
	x := StickyItem{Text: text, CreatedAt: now()}
	var n int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM sticky`).Scan(&n); err != nil {
		return x, err
	}
	if n >= maxStickyItems {
		return x, ErrTooMany
	}
	res, err := s.db.Exec(`INSERT INTO sticky(text,created_at) VALUES(?,?)`, x.Text, x.CreatedAt)
	if err != nil {
		return x, err
	}
	x.ID, err = res.LastInsertId()
	return x, err
}

func (s *Store) UpdateSticky(id int64, text *string, done *bool) (StickyItem, error) {
	var x StickyItem
	if text != nil {
		if _, err := s.db.Exec(`UPDATE sticky SET text=? WHERE id=?`, *text, id); err != nil {
			return x, err
		}
	}
	if done != nil {
		if _, err := s.db.Exec(`UPDATE sticky SET done=? WHERE id=?`, *done, id); err != nil {
			return x, err
		}
	}
	err := s.db.QueryRow(`SELECT id,text,done,created_at FROM sticky WHERE id=?`, id).Scan(&x.ID, &x.Text, &x.Done, &x.CreatedAt)
	if err != nil {
		return x, ErrNotFound
	}
	return x, nil
}

func (s *Store) DeleteSticky(id int64) error {
	_, err := s.db.Exec(`DELETE FROM sticky WHERE id=?`, id)
	return err
}

func (s *Store) ClearSticky(all bool) error {
	_, err := s.db.Exec(`DELETE FROM sticky WHERE done=1 OR ?`, all)
	return err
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
			Text string `json:"text"`
		}
		err := decode(r, &in)
		text, ok := stickyText(in.Text)
		if err != nil || !ok {
			badBody(w, err, "text required, up to 500 characters")
			return
		}
		x, err := a.store.AddSticky(text)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, x)
	})
	mux.HandleFunc("PATCH /api/sticky/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Text *string `json:"text"`
			Done *bool   `json:"done"`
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
		x, err := a.store.UpdateSticky(id, in.Text, in.Done)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, x)
	})
	mux.HandleFunc("DELETE /api/sticky/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if err := a.store.DeleteSticky(id); err != nil {
			fail(w, err)
			return
		}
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
		writeJSON(w, map[string]bool{"ok": true})
	})
}
