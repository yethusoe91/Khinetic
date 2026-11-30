package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

const maxQueued = 10

var queueMu sync.Mutex

func (a *App) buildInput(s Session, text string, attIDs []int64) (RunInput, error) {
	atts, err := a.store.PendingAttachments(s.ID, attIDs)
	if err != nil {
		return RunInput{}, err
	}
	in := RunInput{Shown: strings.TrimSpace(text), Attachments: atts}
	in.Prompt = in.Shown + a.cardContext(s.ProjectID, in.Shown)
	if len(atts) > 0 {
		if in.Prompt == "" {
			in.Prompt = "Look at the attached files."
		}
		in.Prompt += attachmentNote(atts)
		in.AddDir = attachDir(a.runner.dataDir, s.ProjectID, s.ID)
	}
	return in, nil
}

type Queued struct {
	ID          int64   `json:"id"`
	Text        string  `json:"text"`
	Attachments []int64 `json:"attachments"`
}

func (s *Store) Enqueue(sessionID int64, text string, atts []Attachment) error {
	ids := make([]int64, 0, len(atts))
	for _, x := range atts {
		ids = append(ids, x.ID)
	}
	raw, _ := json.Marshal(ids)
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM queued WHERE session_id=?`, sessionID).Scan(&n)
	if n >= maxQueued {
		return invalid("at most %d messages can wait for this agent", maxQueued)
	}
	_, err := s.db.Exec(`INSERT INTO queued(session_id,text,attachments,created_at) VALUES(?,?,?,?)`, sessionID, text, string(raw), now())
	return err
}

func (s *Store) Queued(sessionID int64) ([]Queued, error) {
	rows, err := s.db.Query(`SELECT id,text,attachments FROM queued WHERE session_id=? ORDER BY id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Queued{}
	for rows.Next() {
		var q Queued
		var raw string
		if err := rows.Scan(&q.ID, &q.Text, &raw); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(raw), &q.Attachments)
		out = append(out, q)
	}
	return out, rows.Err()
}

func (s *Store) DeleteQueued(sessionID, id int64) error {
	res, err := s.db.Exec(`DELETE FROM queued WHERE session_id=? AND id=?`, sessionID, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) queuedSessions() []int64 {
	rows, err := s.db.Query(`SELECT DISTINCT session_id FROM queued`)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var id int64
		if rows.Scan(&id) == nil {
			out = append(out, id)
		}
	}
	return out
}

func (a *App) drainAllQueues() {
	for _, id := range a.store.queuedSessions() {
		go a.drainQueue(id)
	}
}

func (a *App) drainQueue(sessionID int64) {
	queueMu.Lock()
	defer queueMu.Unlock()
	if a.runner.Running(sessionID) {
		return
	}
	qs, err := a.store.Queued(sessionID)
	if err != nil || len(qs) == 0 {
		return
	}
	s, err := a.store.Session(sessionID)
	if err != nil {
		return
	}
	var texts []string
	var ids []int64
	for _, q := range qs {
		if t := strings.TrimSpace(q.Text); t != "" {
			texts = append(texts, t)
		}
		ids = append(ids, q.Attachments...)
	}
	var valid []int64
	for _, id := range ids {
		if _, err := a.store.PendingAttachments(sessionID, []int64{id}); err == nil {
			valid = append(valid, id)
		}
	}
	if len(valid) > maxAttachments {
		valid = valid[:maxAttachments]
	}
	in, err := a.buildInput(s, strings.Join(texts, "\n\n"), valid)
	if err != nil {
		in, _ = a.buildInput(s, strings.Join(texts, "\n\n"), nil)
	}
	if in.Prompt == "" {
		for _, q := range qs {
			_ = a.store.DeleteQueued(sessionID, q.ID)
		}
		return
	}
	for _, q := range qs {
		_ = a.store.DeleteQueued(sessionID, q.ID)
	}
	go func() {
		err := a.runner.RunInput(context.Background(), s, in, func(string, any) {})
		switch {
		case errors.Is(err, ErrBusy):
			if a.store.Enqueue(sessionID, in.Shown, in.Attachments) == nil {
				go a.drainQueue(sessionID)
			}
		case errors.Is(err, ErrShuttingDown):
			_ = a.store.Enqueue(sessionID, in.Shown, in.Attachments)
		case err != nil && !a.lastUserIs(sessionID, in.Shown) && err.Error() != "stopped":
			_, _ = a.store.AddMessage(sessionID, "error", fmt.Sprintf("Could not send %q: %v", in.Shown, err))
		case err != nil && err.Error() != "stopped":
			_, _ = a.store.AddMessage(sessionID, "error", err.Error())
		}
		a.events.Publish(s.ProjectID)
	}()
	a.events.Publish(s.ProjectID)
}

func (a *App) queueRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/sessions/{id}/inject", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		s, err := a.store.Session(id)
		if err != nil {
			fail(w, err)
			return
		}
		var body struct {
			Text        string  `json:"text"`
			Attachments []int64 `json:"attachments"`
			Auto        bool    `json:"auto"`
		}
		if err := decode(r, &body); err != nil || (strings.TrimSpace(body.Text) == "" && len(body.Attachments) == 0) {
			badBody(w, err, "text required")
			return
		}
		in, err := a.buildInput(s, body.Text, body.Attachments)
		if err != nil {
			fail(w, err)
			return
		}
		if body.Auto && len(in.Attachments) == 0 && a.runner.Running(s.ID) {
			if res, ok := a.answerAside(r, s, in.Shown); ok {
				writeJSON(w, map[string]any{"status": "answered", "btw": res})
				return
			}
		}
		if err := a.runner.Inject(s.ID, in); err == nil {
			writeJSON(w, map[string]string{"status": "sent"})
			return
		}
		if err := a.store.Enqueue(s.ID, in.Shown, in.Attachments); err != nil {
			fail(w, err)
			return
		}
		go a.drainQueue(s.ID)
		writeJSON(w, map[string]string{"status": "queued"})
	})
	mux.HandleFunc("POST /api/sessions/{id}/btw", a.btw)
	mux.HandleFunc("DELETE /api/sessions/{id}/queued/{qid}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		qid, _ := pathID(r, "qid")
		if err := a.store.DeleteQueued(id, qid); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
}

func (a *App) lastUserIs(sessionID int64, text string) bool {
	ms, err := a.store.Messages(sessionID)
	if err != nil {
		return false
	}
	for i := len(ms) - 1; i >= 0; i-- {
		if ms[i].Role == "user" {
			return ms[i].Content == text
		}
	}
	return false
}
