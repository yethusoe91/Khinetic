package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"
)

const (
	scheduleEvery      = 20 * time.Second
	scheduleCatchUp    = 12 * time.Hour
	maxSchedules       = 50
	maxSchedulePrompt  = 4000
	maxScheduleTitle   = 80
	scheduleRunsListed = 20
	scheduleRunsKept   = 200
)

const scheduleSchema = `
CREATE TABLE IF NOT EXISTS schedules (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  agent TEXT NOT NULL,
  prompt TEXT NOT NULL,
  repeat TEXT NOT NULL DEFAULT 'once',
  days INTEGER NOT NULL DEFAULT 0,
  every INTEGER NOT NULL DEFAULT 0,
  at_time TEXT NOT NULL DEFAULT '',
  start_at TEXT NOT NULL DEFAULT '',
  next_at TEXT NOT NULL DEFAULT '',
  fresh INTEGER NOT NULL DEFAULT 0,
  paused INTEGER NOT NULL DEFAULT 0,
  session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS schedule_runs (
  id INTEGER PRIMARY KEY,
  schedule_id INTEGER NOT NULL REFERENCES schedules(id) ON DELETE CASCADE,
  session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL,
  fired_at TEXT NOT NULL,
  status TEXT NOT NULL,
  error TEXT NOT NULL DEFAULT '',
  cost_usd REAL NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS schedule_runs_by_schedule ON schedule_runs(schedule_id, fired_at);
CREATE TABLE IF NOT EXISTS schedule_budgets (
  project_id INTEGER PRIMARY KEY REFERENCES projects(id) ON DELETE CASCADE,
  monthly_usd REAL NOT NULL DEFAULT 0
);`

const (
	RepeatOnce     = "once"
	RepeatDaily    = "daily"
	RepeatWeekdays = "weekdays"
	RepeatWeekly   = "weekly"
	RepeatHourly   = "hourly"
)

const (
	SchedRunning = "running"
	SchedRan     = "ran"
	SchedFailed  = "failed"
	SchedSkipped = "skipped"
	SchedMissed  = "missed"
)

type Schedule struct {
	ID        int64        `json:"id"`
	ProjectID int64        `json:"project_id"`
	Title     string       `json:"title"`
	Agent     string       `json:"agent"`
	Prompt    string       `json:"prompt"`
	Repeat    string       `json:"repeat"`
	Days      []int        `json:"days"`
	Every     int          `json:"every"`
	At        string       `json:"at"`
	Start     string       `json:"start"`
	NextAt    string       `json:"next_at"`
	Fresh     bool         `json:"fresh"`
	Paused    bool         `json:"paused"`
	Trial     bool         `json:"trial"`
	PostCard  bool         `json:"post_card"`
	SessionID *int64       `json:"session_id"`
	CreatedAt string       `json:"created_at"`
	Last      *ScheduleRun `json:"last"`
	WeekCost  float64      `json:"week_cost"`
	WeekTok   int64        `json:"week_tokens"`
	WeekRuns  int          `json:"week_runs"`
}

type ScheduleRun struct {
	ID         int64   `json:"id"`
	ScheduleID int64   `json:"schedule_id"`
	SessionID  *int64  `json:"session_id"`
	FiredAt    string  `json:"fired_at"`
	Status     string  `json:"status"`
	Error      string  `json:"error"`
	CostUSD    float64 `json:"cost_usd"`
	Tokens     int64   `json:"tokens"`
	CardID     *int64  `json:"card_id"`
}

const scheduleCols = `id,project_id,title,agent,prompt,repeat,days,every,at_time,start_at,next_at,fresh,paused,trial,post_card,session_id,created_at`

func scanSchedule(row interface{ Scan(...any) error }) (Schedule, error) {
	var x Schedule
	var days int
	err := row.Scan(&x.ID, &x.ProjectID, &x.Title, &x.Agent, &x.Prompt, &x.Repeat, &days, &x.Every, &x.At, &x.Start, &x.NextAt, &x.Fresh, &x.Paused, &x.Trial, &x.PostCard, &x.SessionID, &x.CreatedAt)
	x.Days = maskDays(days)
	return x, err
}

func daysMask(days []int) int {
	m := 0
	for _, d := range days {
		if d >= 0 && d <= 6 {
			m |= 1 << d
		}
	}
	return m
}

func maskDays(m int) []int {
	out := []int{}
	for d := 0; d <= 6; d++ {
		if m&(1<<d) != 0 {
			out = append(out, d)
		}
	}
	return out
}

func clockTime(raw string) (int, int, bool) {
	h, m, ok := strings.Cut(raw, ":")
	if !ok || len(h) == 0 || len(h) > 2 || len(m) != 2 {
		return 0, 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 {
		return 0, 0, false
	}
	return hh, mm, true
}

func (x Schedule) allows(d time.Weekday) bool {
	switch x.Repeat {
	case RepeatWeekdays:
		return d != time.Saturday && d != time.Sunday
	case RepeatWeekly:
		return daysMask(x.Days)&(1<<int(d)) != 0
	}
	return true
}

func nextRun(x Schedule, after time.Time, loc *time.Location) (time.Time, bool) {
	if x.Repeat == RepeatOnce {
		t, err := time.Parse(time.RFC3339, x.Start)
		if err != nil || !t.After(after) {
			return time.Time{}, false
		}
		return t, true
	}
	h, m, ok := clockTime(x.At)
	if !ok {
		return time.Time{}, false
	}
	a := after.In(loc)
	if x.Repeat == RepeatHourly {
		if x.Every < 1 {
			return time.Time{}, false
		}
		step := time.Duration(x.Every) * time.Hour
		t := time.Date(a.Year(), a.Month(), a.Day(), h, m, 0, 0, loc)
		for t.After(after) {
			t = t.Add(-step)
		}
		for !t.After(after) {
			t = t.Add(step)
		}
		return t, true
	}
	for d := 0; d <= 8; d++ {
		t := time.Date(a.Year(), a.Month(), a.Day()+d, h, m, 0, 0, loc)
		if t.After(after) && x.allows(t.Weekday()) {
			return t, true
		}
	}
	return time.Time{}, false
}

func cleanSchedule(x Schedule, at time.Time) (Schedule, error) {
	x.Prompt = strings.TrimSpace(x.Prompt)
	if x.Prompt == "" || utf8.RuneCountInString(x.Prompt) > maxSchedulePrompt {
		return x, invalid("prompt required, up to %d characters", maxSchedulePrompt)
	}
	x.Title = strings.Join(strings.Fields(x.Title), " ")
	if x.Title == "" {
		x.Title = strings.Join(strings.Fields(x.Prompt), " ")
	}
	if r := []rune(x.Title); len(r) > maxScheduleTitle {
		x.Title = strings.TrimSpace(string(r[:maxScheduleTitle-1])) + "…"
	}
	if !knownAgent(x.Agent) {
		return x, invalid("unknown agent %q", x.Agent)
	}
	switch x.Repeat {
	case RepeatOnce:
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(x.Start))
		if err != nil {
			return x, invalid("pick a date and time")
		}
		if t.After(at.AddDate(1, 0, 1)) {
			return x, invalid("pick a time within a year")
		}
		x.Start = t.UTC().Format(time.RFC3339)
		x.At, x.Every, x.Days = "", 0, []int{}
	case RepeatDaily, RepeatWeekdays, RepeatWeekly, RepeatHourly:
		if _, _, ok := clockTime(x.At); !ok {
			return x, invalid("pick a time of day as HH:MM")
		}
		x.Start = ""
		if x.Repeat == RepeatHourly {
			if x.Every < 1 || x.Every > 24 {
				return x, invalid("repeat every 1 to 24 hours")
			}
		} else {
			x.Every = 0
		}
		if x.Repeat == RepeatWeekly {
			x.Days = maskDays(daysMask(x.Days))
			if len(x.Days) == 0 {
				return x, invalid("pick at least one day")
			}
		} else {
			x.Days = []int{}
		}
	default:
		return x, invalid("repeat must be once, daily, weekdays, weekly or hourly")
	}
	x.NextAt = ""
	if !x.Paused {
		if t, ok := nextRun(x, at, time.Local); ok {
			x.NextAt = t.UTC().Format(time.RFC3339)
		} else if x.Repeat == RepeatOnce {
			return x, invalid("pick a time in the future")
		}
	}
	return x, nil
}

func (s *Store) schedulesWhere(q string, args ...any) ([]Schedule, error) {
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Schedule{}
	for rows.Next() {
		x, err := scanSchedule(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) withStats(xs []Schedule) []Schedule {
	week := time.Now().AddDate(0, 0, -7).UTC().Format(time.RFC3339)
	for i := range xs {
		_ = s.db.QueryRow(`SELECT COALESCE(SUM(cost_usd),0), COALESCE(SUM(tokens),0), COUNT(*) FROM schedule_runs WHERE schedule_id=? AND fired_at>=? AND status IN ('ran','failed','running')`, xs[i].ID, week).
			Scan(&xs[i].WeekCost, &xs[i].WeekTok, &xs[i].WeekRuns)
		if runs, err := s.ScheduleRuns(xs[i].ID, 1); err == nil && len(runs) > 0 {
			xs[i].Last = &runs[0]
		}
	}
	return xs
}

func (s *Store) Schedules(projectID int64) ([]Schedule, error) {
	xs, err := s.schedulesWhere(`SELECT `+scheduleCols+` FROM schedules WHERE project_id=? ORDER BY paused, CASE next_at WHEN '' THEN 1 ELSE 0 END, next_at, id`, projectID)
	if err != nil {
		return nil, err
	}
	return s.withStats(xs), nil
}

func (s *Store) Schedule(id int64) (Schedule, error) {
	x, err := scanSchedule(s.db.QueryRow(`SELECT `+scheduleCols+` FROM schedules WHERE id=?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	if err != nil {
		return x, err
	}
	return s.withStats([]Schedule{x})[0], nil
}

func (s *Store) CreateSchedule(x Schedule) (Schedule, error) {
	var n int
	_ = s.db.QueryRow(`SELECT COUNT(*) FROM schedules WHERE project_id=?`, x.ProjectID).Scan(&n)
	if n >= maxSchedules {
		return x, invalid("a project can have at most %d schedules", maxSchedules)
	}
	res, err := s.db.Exec(`INSERT INTO schedules(project_id,title,agent,prompt,repeat,days,every,at_time,start_at,next_at,fresh,paused,trial,post_card,session_id,created_at) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		x.ProjectID, x.Title, x.Agent, x.Prompt, x.Repeat, daysMask(x.Days), x.Every, x.At, x.Start, x.NextAt, x.Fresh, x.Paused, x.Trial, x.PostCard, x.SessionID, now())
	if err != nil {
		return x, err
	}
	id, _ := res.LastInsertId()
	return s.Schedule(id)
}

func (s *Store) UpdateSchedule(x Schedule) (Schedule, error) {
	res, err := s.db.Exec(`UPDATE schedules SET title=?,agent=?,prompt=?,repeat=?,days=?,every=?,at_time=?,start_at=?,next_at=?,fresh=?,paused=?,trial=?,post_card=? WHERE id=?`,
		x.Title, x.Agent, x.Prompt, x.Repeat, daysMask(x.Days), x.Every, x.At, x.Start, x.NextAt, x.Fresh, x.Paused, x.Trial, x.PostCard, x.ID)
	if err != nil {
		return x, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return x, ErrNotFound
	}
	return s.Schedule(x.ID)
}

func (s *Store) DeleteSchedule(id int64) error {
	res, err := s.db.Exec(`DELETE FROM schedules WHERE id=?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) DueSchedules(at time.Time) ([]Schedule, error) {
	return s.schedulesWhere(`SELECT `+scheduleCols+` FROM schedules WHERE paused=0 AND next_at<>'' AND next_at<=? ORDER BY next_at`, at.UTC().Format(time.RFC3339))
}

func (s *Store) claimSchedule(id int64, was, next string) bool {
	res, err := s.db.Exec(`UPDATE schedules SET next_at=? WHERE id=? AND next_at=? AND paused=0`, next, id, was)
	if err != nil {
		return false
	}
	n, _ := res.RowsAffected()
	return n == 1
}

func (s *Store) setScheduleSession(id, sessionID int64) {
	_, _ = s.db.Exec(`UPDATE schedules SET session_id=? WHERE id=?`, sessionID, id)
}

func (s *Store) addScheduleRun(r ScheduleRun) (int64, error) {
	res, err := s.db.Exec(`INSERT INTO schedule_runs(schedule_id,session_id,fired_at,status,error,cost_usd,tokens) VALUES(?,?,?,?,?,?,?)`, r.ScheduleID, r.SessionID, r.FiredAt, r.Status, r.Error, r.CostUSD, r.Tokens)
	if err != nil {
		return 0, err
	}
	_, _ = s.db.Exec(`DELETE FROM schedule_runs WHERE schedule_id=? AND id NOT IN (SELECT id FROM schedule_runs WHERE schedule_id=? ORDER BY id DESC LIMIT ?)`, r.ScheduleID, r.ScheduleID, scheduleRunsKept)
	return res.LastInsertId()
}

const chatGoneMsg = "the chat this schedule posts to was deleted, so it is paused; resume it to post to a new chat"

func (s *Store) pauseSchedulesForChat(sessionID int64) []int64 {
	rows, err := s.db.Query(`SELECT id,project_id FROM schedules WHERE session_id=? AND fresh=0 AND paused=0`, sessionID)
	if err != nil {
		return nil
	}
	var ids, projects []int64
	for rows.Next() {
		var id, pid int64
		if rows.Scan(&id, &pid) == nil {
			ids, projects = append(ids, id), append(projects, pid)
		}
	}
	rows.Close()
	for _, id := range ids {
		_, _ = s.db.Exec(`UPDATE schedules SET paused=1, next_at='' WHERE id=?`, id)
		_, _ = s.addScheduleRun(ScheduleRun{ScheduleID: id, FiredAt: now(), Status: SchedFailed, Error: chatGoneMsg})
	}
	return projects
}

func (s *Store) setScheduleRunCard(runID, cardID int64) {
	_, _ = s.db.Exec(`UPDATE schedule_runs SET card_id=? WHERE id=?`, cardID, runID)
}

func (s *Store) finishScheduleRun(id int64, status, msg string, cost float64, tokens int64) {
	_, _ = s.db.Exec(`UPDATE schedule_runs SET status=?, error=?, cost_usd=?, tokens=? WHERE id=?`, status, msg, cost, tokens, id)
}

func (s *Store) ScheduleRuns(scheduleID int64, limit int) ([]ScheduleRun, error) {
	rows, err := s.db.Query(`SELECT id,schedule_id,session_id,fired_at,status,error,cost_usd,tokens,card_id FROM schedule_runs WHERE schedule_id=? ORDER BY id DESC LIMIT ?`, scheduleID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScheduleRun{}
	for rows.Next() {
		var r ScheduleRun
		if err := rows.Scan(&r.ID, &r.ScheduleID, &r.SessionID, &r.FiredAt, &r.Status, &r.Error, &r.CostUSD, &r.Tokens, &r.CardID); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *Store) runUsageSince(sessionID int64, since string) (float64, int64) {
	var c float64
	var t int64
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(cost_usd),0), COALESCE(SUM(`+runTokensSQL+`),0) FROM runs WHERE session_id=? AND started_at>=?`, sessionID, since).Scan(&c, &t)
	return c, t
}

const maxScheduleBudget = 10000

const maxScheduleTokens = 100_000_000_000

type ScheduleBudget struct {
	MonthlyUSD    float64 `json:"monthly_usd"`
	SpentUSD      float64 `json:"spent_usd"`
	MonthlyTokens int64   `json:"monthly_tokens"`
	SpentTokens   int64   `json:"spent_tokens"`
	Since         string  `json:"since"`
}

func monthStart(at time.Time, loc *time.Location) time.Time {
	t := at.In(loc)
	return time.Date(t.Year(), t.Month(), 1, 0, 0, 0, 0, loc)
}

func (s *Store) scheduleBudget(projectID int64, at time.Time) ScheduleBudget {
	b := ScheduleBudget{Since: monthStart(at, time.Local).UTC().Format(time.RFC3339)}
	_ = s.db.QueryRow(`SELECT monthly_usd, monthly_tokens FROM schedule_budgets WHERE project_id=?`, projectID).Scan(&b.MonthlyUSD, &b.MonthlyTokens)
	_ = s.db.QueryRow(`SELECT COALESCE(SUM(sr.cost_usd),0), COALESCE(SUM(sr.tokens),0) FROM schedule_runs sr JOIN schedules sc ON sc.id=sr.schedule_id WHERE sc.project_id=? AND sr.fired_at>=?`, projectID, b.Since).Scan(&b.SpentUSD, &b.SpentTokens)
	return b
}

func (s *Store) setScheduleBudget(projectID int64, usd float64, tokens int64) error {
	_, err := s.db.Exec(`INSERT INTO schedule_budgets(project_id,monthly_usd,monthly_tokens) VALUES(?,?,?) ON CONFLICT(project_id) DO UPDATE SET monthly_usd=excluded.monthly_usd, monthly_tokens=excluded.monthly_tokens`, projectID, usd, tokens)
	return err
}

func (b ScheduleBudget) reached() bool {
	return (b.MonthlyUSD > 0 && b.SpentUSD >= b.MonthlyUSD) || (b.MonthlyTokens > 0 && b.SpentTokens >= b.MonthlyTokens)
}

func (b ScheduleBudget) limitText() string {
	if b.MonthlyTokens > 0 && b.SpentTokens >= b.MonthlyTokens {
		return tokenText(b.MonthlyTokens) + " token"
	}
	return fmt.Sprintf("$%.2f", b.MonthlyUSD)
}

func (s *Store) endTrial(id int64) {
	_, _ = s.db.Exec(`UPDATE schedules SET trial=0, paused=1, next_at='' WHERE id=? AND trial=1`, id)
}

func (s *Store) clearStaleScheduleRuns() {
	_, _ = s.db.Exec(`UPDATE schedule_runs SET status='failed', error='Khinetic closed during the run' WHERE status='running'`)
}

var schedBusy sync.Map

func (a *App) schedPending() int {
	active := map[int64]bool{}
	for _, r := range a.runner.Active() {
		active[r.SessionID] = true
	}
	n := 0
	schedBusy.Range(func(_, v any) bool {
		if sid := v.(*atomic.Int64).Load(); sid == 0 || !active[sid] {
			n++
		}
		return true
	})
	return n
}

func (a *App) scheduleLoop(ctx context.Context) {
	a.store.clearStaleScheduleRuns()
	t := time.NewTicker(scheduleEvery)
	defer t.Stop()
	nn := &nightNotes{last: time.Now()}
	for {
		a.fireSchedules(time.Now())
		a.maybeNightDigest(nn, time.Now())
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (a *App) fireSchedules(at time.Time) {
	due, err := a.store.DueSchedules(at)
	if err != nil {
		return
	}
	room := maxRuns - len(a.runner.Active()) - a.schedPending()
	for _, x := range due {
		fired, _ := time.Parse(time.RFC3339, x.NextAt)
		late := at.Sub(fired) > scheduleCatchUp
		next := ""
		if t, ok := nextRun(x, at, time.Local); ok {
			next = t.UTC().Format(time.RFC3339)
		}
		if late {
			if a.store.claimSchedule(x.ID, x.NextAt, next) {
				_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: x.NextAt, Status: SchedMissed, Error: "Khinetic was closed or the Mac was asleep"})
				a.events.Publish(x.ProjectID)
			}
			continue
		}
		if room <= 0 {
			continue
		}
		if b := a.store.scheduleBudget(x.ProjectID, at); b.reached() {
			if a.store.claimSchedule(x.ID, x.NextAt, next) {
				_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: x.NextAt, Status: SchedSkipped, Error: fmt.Sprintf("this project reached its %s monthly limit for scheduled runs", b.limitText())})
				a.events.Publish(x.ProjectID)
			}
			continue
		}
		slot := new(atomic.Int64)
		if _, busy := schedBusy.LoadOrStore(x.ID, slot); busy {
			if a.store.claimSchedule(x.ID, x.NextAt, next) {
				_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: x.NextAt, Status: SchedSkipped, Error: "the previous run was still going"})
				a.events.Publish(x.ProjectID)
			}
			continue
		}
		if !a.store.claimSchedule(x.ID, x.NextAt, next) {
			schedBusy.Delete(x.ID)
			continue
		}
		room--
		if x.Trial {
			go a.runTrial(x, x.NextAt, slot)
			continue
		}
		go a.runClaimed(x, x.NextAt, slot)
	}
}

func sameTiming(x, y Schedule) bool {
	return x.Repeat == y.Repeat && daysMask(x.Days) == daysMask(y.Days) && x.Every == y.Every && x.At == y.At && x.Start == y.Start
}

func (a *App) scheduleSession(x Schedule, firedAt string) (Session, error) {
	if !x.Fresh && x.SessionID != nil {
		s, err := a.store.Session(*x.SessionID)
		if err == nil && s.ProjectID == x.ProjectID {
			return s, nil
		}
		if err != nil && !errors.Is(err, ErrNotFound) {
			return s, err
		}
	}
	title := x.Title
	if x.Fresh {
		if t, err := time.Parse(time.RFC3339, firedAt); err == nil {
			title = fmt.Sprintf("%s · %s", x.Title, t.In(time.Local).Format("Jan 2 15:04"))
		}
	}
	s, err := a.store.CreateSession(x.ProjectID, title, x.Agent, nil)
	if err != nil {
		return s, err
	}
	if !x.Fresh {
		a.store.setScheduleSession(x.ID, s.ID)
	}
	return s, nil
}

func (a *App) runTrial(x Schedule, firedAt string, slot *atomic.Int64) {
	t := x
	t.Fresh = true
	t.Title = "Trial · " + x.Title
	a.runClaimed(t, firedAt, slot)
	a.store.endTrial(x.ID)
	a.events.Publish(x.ProjectID)
}

func (a *App) runSchedule(x Schedule, firedAt string) {
	slot := new(atomic.Int64)
	if _, loaded := schedBusy.LoadOrStore(x.ID, slot); loaded {
		_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: firedAt, Status: SchedSkipped, Error: "the previous run was still going"})
		a.events.Publish(x.ProjectID)
		return
	}
	a.runClaimed(x, firedAt, slot)
}

func (a *App) runClaimed(x Schedule, firedAt string, slot *atomic.Int64) {
	defer schedBusy.Delete(x.ID)
	defer a.events.Publish(x.ProjectID)
	s, err := a.scheduleSession(x, firedAt)
	if err != nil {
		_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: firedAt, Status: SchedFailed, Error: err.Error()})
		return
	}
	slot.Store(s.ID)
	if a.runner.Running(s.ID) {
		_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, SessionID: &s.ID, FiredAt: firedAt, Status: SchedSkipped, Error: "the agent was still busy in this chat"})
		return
	}
	started := now()
	id, err := a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, SessionID: &s.ID, FiredAt: firedAt, Status: SchedRunning})
	if err != nil {
		log.Printf("schedule %d: could not record run: %v", x.ID, err)
		return
	}
	a.events.Publish(x.ProjectID)
	in, err := a.buildInput(s, x.Prompt, nil)
	if err == nil {
		err = a.runner.RunInput(context.Background(), s, in, func(string, any) {})
	}
	status, msg := SchedRan, ""
	switch {
	case errors.Is(err, ErrBusy):
		status, msg = SchedSkipped, "the agent was still busy in this chat"
	case err != nil:
		status, msg = SchedFailed, err.Error()
	}
	cost, tokens := a.store.runUsageSince(s.ID, started)
	a.store.finishScheduleRun(id, status, msg, cost, tokens)
	if status == SchedRan && x.PostCard {
		a.postScheduleCard(x, s, id, firedAt)
	}
}

const maxCardBody = 20000

const CardFromSchedule = "schedule"

func (a *App) postScheduleCard(x Schedule, s Session, runID int64, firedAt string) {
	reply := strings.TrimSpace(a.store.LastAssistant(s.ID))
	if reply == "" {
		return
	}
	if len(reply) > maxCardBody {
		reply = strings.ToValidUTF8(reply[:maxCardBody], "") + "\n\n…"
	}
	day := time.Now()
	if t, err := time.Parse(time.RFC3339, firedAt); err == nil {
		day = t.Local()
	}
	c, err := a.store.SaveCard(Card{ProjectID: x.ProjectID, Title: x.Title + " · " + day.Format("Mon Jan 2"), Body: reply, Column: "todo", Kind: "task", Origin: CardFromSchedule, By: x.Agent})
	if err != nil {
		log.Printf("schedule %d: could not post card: %v", x.ID, err)
		return
	}
	a.store.setScheduleRunCard(runID, c.ID)
	a.events.Publish(x.ProjectID)
}

func (a *App) scheduleRoutes(mux *http.ServeMux) {
	type input struct {
		Title  string `json:"title"`
		Agent  string `json:"agent"`
		Prompt string `json:"prompt"`
		Repeat string `json:"repeat"`
		Days   []int  `json:"days"`
		Every  int    `json:"every"`
		At     string `json:"at"`
		Start  string `json:"start"`
		Fresh  bool   `json:"fresh"`
		Paused bool   `json:"paused"`
		Trial  bool   `json:"trial"`
		Card   bool   `json:"post_card"`
		Chat   *int64 `json:"session_id"`
	}
	fromInput := func(in input) Schedule {
		return Schedule{Title: in.Title, Agent: in.Agent, Prompt: in.Prompt, Repeat: in.Repeat, Days: in.Days, Every: in.Every, At: in.At, Start: in.Start, Fresh: in.Fresh, Paused: in.Paused, Trial: in.Trial, PostCard: in.Card}
	}
	mux.HandleFunc("GET /api/projects/{id}/schedules", func(w http.ResponseWriter, r *http.Request) {
		pid, _ := pathID(r, "id")
		if _, err := a.store.Project(pid); err != nil {
			fail(w, err)
			return
		}
		xs, err := a.store.Schedules(pid)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, xs)
	})
	mux.HandleFunc("POST /api/projects/{id}/schedules", func(w http.ResponseWriter, r *http.Request) {
		pid, _ := pathID(r, "id")
		if _, err := a.store.Project(pid); err != nil {
			fail(w, err)
			return
		}
		var in input
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		x, err := cleanSchedule(fromInput(in), time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		x.ProjectID = pid
		if in.Chat != nil && !x.Fresh {
			s, err := a.store.Session(*in.Chat)
			if err != nil || s.ProjectID != pid {
				bad(w, "that chat is not in this project")
				return
			}
			x.SessionID = &s.ID
		}
		x, err = a.store.CreateSchedule(x)
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(pid)
		writeJSON(w, x)
	})
	mux.HandleFunc("PUT /api/schedules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		old, err := a.store.Schedule(id)
		if err != nil {
			fail(w, err)
			return
		}
		var in input
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		x, err := cleanSchedule(fromInput(in), time.Now())
		if err != nil {
			fail(w, err)
			return
		}
		x.ID, x.ProjectID = old.ID, old.ProjectID
		if !x.Paused && !old.Paused && sameTiming(x, old) && old.NextAt != "" && old.NextAt <= time.Now().UTC().Format(time.RFC3339) {
			x.NextAt = old.NextAt
		}
		x, err = a.store.UpdateSchedule(x)
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(x.ProjectID)
		writeJSON(w, x)
	})
	mux.HandleFunc("DELETE /api/schedules/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		x, err := a.store.Schedule(id)
		if err == nil {
			err = a.store.DeleteSchedule(id)
		}
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(x.ProjectID)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /api/projects/{id}/schedule-budget", func(w http.ResponseWriter, r *http.Request) {
		pid, _ := pathID(r, "id")
		if _, err := a.store.Project(pid); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, a.store.scheduleBudget(pid, time.Now()))
	})
	mux.HandleFunc("PUT /api/projects/{id}/schedule-budget", func(w http.ResponseWriter, r *http.Request) {
		pid, _ := pathID(r, "id")
		if _, err := a.store.Project(pid); err != nil {
			fail(w, err)
			return
		}
		var in struct {
			MonthlyUSD    float64 `json:"monthly_usd"`
			MonthlyTokens int64   `json:"monthly_tokens"`
		}
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		if in.MonthlyUSD < 0 || in.MonthlyUSD > maxScheduleBudget || math.IsNaN(in.MonthlyUSD) {
			fail(w, invalid("the monthly limit must be between $0 and $%d", maxScheduleBudget))
			return
		}
		if in.MonthlyTokens < 0 || in.MonthlyTokens > maxScheduleTokens {
			fail(w, invalid("the monthly token limit must be between 0 and %d", int64(maxScheduleTokens)))
			return
		}
		if err := a.store.setScheduleBudget(pid, math.Round(in.MonthlyUSD*100)/100, in.MonthlyTokens); err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(pid)
		writeJSON(w, a.store.scheduleBudget(pid, time.Now()))
	})
	mux.HandleFunc("POST /api/schedules/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		x, err := a.store.Schedule(id)
		if err != nil {
			fail(w, err)
			return
		}
		if _, busy := schedBusy.Load(x.ID); busy {
			fail(w, fmt.Errorf("%w: this schedule is already running", ErrBusy))
			return
		}
		if len(a.runner.Active()) >= maxRuns {
			fail(w, fmt.Errorf("%w: %d agents are already working; try again when one finishes", ErrTooMany, maxRuns))
			return
		}
		go a.runSchedule(x, now())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusAccepted)
		_, _ = w.Write([]byte(`{"ok":true}`))
	})
	mux.HandleFunc("GET /api/schedules/{id}/runs", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if _, err := a.store.Schedule(id); err != nil {
			fail(w, err)
			return
		}
		runs, err := a.store.ScheduleRuns(id, scheduleRunsListed)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, runs)
	})
}
