package main

import (
	"encoding/json"
	"strings"
	"time"
)

const taskStartSlack = 3 * time.Second

func (s *Store) SetSessionParent(id, parent int64) error {
	_, err := s.db.Exec(`UPDATE sessions SET parent_id=? WHERE id=?`, parent, id)
	return err
}

func (s *Store) mainChat(projectID, id int64) int64 {
	for range 10 {
		x, err := s.Session(id)
		if err != nil || x.ProjectID != projectID {
			return 0
		}
		if x.CardID == nil && x.ParentID == nil {
			return x.ID
		}
		if x.ParentID == nil {
			return 0
		}
		id = *x.ParentID
	}
	return 0
}

type oldTool struct {
	session, project int64
	text             string
	at               time.Time
}

func (s *Store) linkOldTasks() error {
	var done int
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM counters WHERE name='task_parents'`).Scan(&done); err != nil || done > 0 {
		return err
	}
	tools, err := s.oldTools()
	if err != nil {
		return err
	}
	fromChat, err := s.proposedCards()
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()

	type row struct {
		id, project int64
		card        *int64
		title       string
		at          time.Time
	}
	read := func(q string) ([]row, error) {
		rows, err := tx.Query(q)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []row{}
		for rows.Next() {
			var x row
			var at string
			if err := rows.Scan(&x.id, &x.project, &x.card, &x.title, &at); err != nil {
				return nil, err
			}
			x.at, _ = time.Parse(time.RFC3339, at)
			out = append(out, x)
		}
		return out, rows.Err()
	}
	nearest := func(x row, match func(string) bool) int64 {
		best, gap := int64(0), taskStartSlack+1
		for _, t := range tools {
			d := x.at.Sub(t.at).Abs()
			if t.project == x.project && d < gap && match(t.text) {
				best, gap = t.session, d
			}
		}
		return best
	}

	cards, err := read(`SELECT id,project_id,NULL,title,created_at FROM cards WHERE from_chat IS NULL`)
	if err != nil {
		return err
	}
	for _, c := range cards {
		chat := fromChat[c.id]
		if chat == 0 {
			chat = nearest(c, func(t string) bool {
				name, ok := strings.CutPrefix(t, "board add · ")
				return ok && strings.HasPrefix(c.title, strings.TrimSuffix(name, "…"))
			})
		}
		if chat == 0 {
			continue
		}
		fromChat[c.id] = chat
		if _, err := tx.Exec(`UPDATE cards SET from_chat=? WHERE id=?`, chat, c.id); err != nil {
			return err
		}
	}
	tasks, err := read(`SELECT id,project_id,card_id,title,created_at FROM sessions WHERE card_id IS NOT NULL AND parent_id IS NULL`)
	if err != nil {
		return err
	}
	for _, x := range tasks {
		chat := nearest(x, func(t string) bool { return strings.HasPrefix(t, "task run") })
		if chat == 0 {
			chat = fromChat[*x.card]
		}
		if chat == 0 {
			continue
		}
		if _, err := tx.Exec(`UPDATE sessions SET parent_id=? WHERE id=?`, chat, x.id); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`INSERT OR IGNORE INTO counters(name, value) VALUES ('task_parents', 1)`); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *Store) oldTools() ([]oldTool, error) {
	rows, err := s.db.Query(`SELECT m.session_id, s.project_id, m.content, m.created_at FROM messages m JOIN sessions s ON s.id=m.session_id
		WHERE m.role='tool' AND s.card_id IS NULL AND (m.content LIKE 'task run%' OR m.content LIKE 'board add%')`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []oldTool{}
	for rows.Next() {
		var t oldTool
		var at string
		if err := rows.Scan(&t.session, &t.project, &t.text, &at); err != nil {
			return nil, err
		}
		t.at, _ = time.Parse(time.RFC3339, at)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) proposedCards() (map[int64]int64, error) {
	rows, err := s.db.Query(`SELECT m.session_id, m.content FROM messages m JOIN sessions s ON s.id=m.session_id
		WHERE m.role='proposal' AND s.card_id IS NULL`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]int64{}
	for rows.Next() {
		var chat int64
		var body string
		if err := rows.Scan(&chat, &body); err != nil {
			return nil, err
		}
		var p Proposal
		if json.Unmarshal([]byte(body), &p) != nil {
			continue
		}
		for _, c := range p.Cards {
			if c.CardID != 0 {
				out[c.CardID] = chat
			}
		}
	}
	return out, rows.Err()
}
