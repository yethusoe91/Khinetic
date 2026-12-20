package main

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"slices"
)

const depsSchema = `
CREATE TABLE IF NOT EXISTS card_deps (
  card_id INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  depends_on INTEGER NOT NULL REFERENCES cards(id) ON DELETE CASCADE,
  PRIMARY KEY (card_id, depends_on)
);
CREATE INDEX IF NOT EXISTS card_deps_on ON card_deps(depends_on);
`

const maxDeps = 10

var runAgents = []string{"pm", "qa", "qapm", "dev", "helper"}

func (s *Store) fillDeps(cs []Card) error {
	if len(cs) == 0 {
		return nil
	}
	at := map[int64]int{}
	for i := range cs {
		at[cs[i].ID] = i
		cs[i].WaitsFor = []int64{}
	}
	rows, err := s.db.Query(`SELECT d.card_id, d.depends_on, c.col FROM card_deps d JOIN cards c ON c.id=d.depends_on
		JOIN cards me ON me.id=d.card_id WHERE me.project_id=? ORDER BY d.card_id, d.depends_on`, cs[0].ProjectID)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id, dep int64
		var col string
		if err := rows.Scan(&id, &dep, &col); err != nil {
			return err
		}
		i, ok := at[id]
		if !ok {
			continue
		}
		cs[i].WaitsFor = append(cs[i].WaitsFor, dep)
		if col != "done" {
			cs[i].Blocked = true
		}
	}
	return rows.Err()
}

func (s *Store) dependsOn(id int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT depends_on FROM card_deps WHERE card_id=?`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var x int64
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) reaches(from, target int64) (bool, error) {
	seen := map[int64]bool{}
	stack := []int64{from}
	for len(stack) > 0 {
		x := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if x == target {
			return true, nil
		}
		if seen[x] {
			continue
		}
		seen[x] = true
		next, err := s.dependsOn(x)
		if err != nil {
			return false, err
		}
		stack = append(stack, next...)
	}
	return false, nil
}

func (s *Store) checkDeps(c Card, deps []int64) ([]int64, error) {
	clean := []int64{}
	for _, d := range deps {
		if !slices.Contains(clean, d) {
			clean = append(clean, d)
		}
	}
	if len(clean) > maxDeps {
		return nil, invalid("a card can wait for at most %d cards", maxDeps)
	}
	for _, d := range clean {
		if d == c.ID {
			return nil, invalid("a card can't wait for itself")
		}
		other, err := s.Card(d)
		if errors.Is(err, ErrNotFound) || (err == nil && other.ProjectID != c.ProjectID) {
			return nil, invalid("card #%d is not on this board", d)
		}
		if err != nil {
			return nil, err
		}
		if c.ID == 0 {
			continue
		}
		loop, err := s.reaches(d, c.ID)
		if err != nil {
			return nil, err
		}
		if loop {
			return nil, invalid("#%d already waits for #%d, so #%d can't wait for it", d, c.ID, c.ID)
		}
	}
	return clean, nil
}

func writeDeps(tx *sql.Tx, id int64, deps []int64) error {
	if _, err := tx.Exec(`DELETE FROM card_deps WHERE card_id=?`, id); err != nil {
		return err
	}
	for _, d := range deps {
		if _, err := tx.Exec(`INSERT INTO card_deps(card_id, depends_on) VALUES(?,?)`, id, d); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) SetDeps(c Card, deps []int64) error {
	s.depsMu.Lock()
	defer s.depsMu.Unlock()
	clean, err := s.checkDeps(c, deps)
	if err != nil {
		return err
	}
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := writeDeps(tx, c.ID, clean); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if c, err := s.Card(c.ID); err == nil {
		s.maybeReady(c)
	}
	return nil
}

func (s *Store) maybeReady(c Card) {
	if s.onReady != nil && c.Column == "todo" && c.RunAgent != "" && len(c.WaitsFor) > 0 && !c.Blocked {
		go s.onReady(c.ID)
	}
}

func (s *Store) dependents(id int64) ([]int64, error) {
	rows, err := s.db.Query(`SELECT card_id FROM card_deps WHERE depends_on=? ORDER BY card_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var x int64
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) setAutoPending(id int64, on bool) {
	_, _ = s.db.Exec(`UPDATE cards SET auto_pending=? WHERE id=?`, on, id)
}

func (s *Store) autoPending() ([]int64, error) {
	rows, err := s.db.Query(`SELECT id FROM cards WHERE auto_pending=1 ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []int64
	for rows.Next() {
		var x int64
		if err := rows.Scan(&x); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (a *App) cardDone(id int64) {
	ids, err := a.store.dependents(id)
	if err != nil {
		log.Printf("dependents of #%d: %v", id, err)
		return
	}
	for _, x := range ids {
		a.startIfReady(x)
	}
}

func (a *App) startIfReady(id int64) {
	a.auto.Lock()
	defer a.auto.Unlock()
	c, err := a.store.Card(id)
	if err != nil || c.Column != "todo" || c.Blocked || len(c.WaitsFor) == 0 || c.RunAgent == "" {
		a.store.setAutoPending(id, false)
		if err == nil {
			a.events.Publish(c.ProjectID)
		}
		return
	}
	_, err = a.startTask(c, c.RunAgent)
	switch {
	case errors.Is(err, ErrTooMany):
		a.store.setAutoPending(id, true)
	case err != nil:
		a.store.setAutoPending(id, false)
		log.Printf("auto-run card #%d: %v", id, err)
	default:
		a.store.setAutoPending(id, false)
	}
	a.events.Publish(c.ProjectID)
}

func (a *App) startPending() {
	ids, err := a.store.autoPending()
	if err != nil {
		return
	}
	for _, id := range ids {
		a.startIfReady(id)
	}
}

func depsText(c Card) string {
	if len(c.WaitsFor) == 0 {
		return ""
	}
	s := " waits for"
	for _, d := range c.WaitsFor {
		s += fmt.Sprintf(" #%d", d)
	}
	if !c.Blocked {
		s += " (ready)"
	}
	return s
}

func (a *App) runIdle(sessionID int64) {
	a.drainQueue(sessionID)
	a.startPending()
}

func runText(c Card) string {
	if c.RunAgent == "" || len(c.WaitsFor) == 0 || c.Column != "todo" {
		return ""
	}
	return ", then " + c.RunAgent + " starts it"
}
