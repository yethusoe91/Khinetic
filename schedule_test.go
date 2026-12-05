package main

import (
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestNextRun(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip("no tz data")
	}
	at := func(s string) time.Time {
		v, err := time.ParseInLocation("2006-01-02 15:04", s, ny)
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
	cases := []struct {
		name  string
		x     Schedule
		after string
		want  string
	}{
		{"daily later today", Schedule{Repeat: RepeatDaily, At: "09:00"}, "2026-12-07 08:00", "2026-12-07 09:00"},
		{"daily at the minute moves on", Schedule{Repeat: RepeatDaily, At: "09:00"}, "2026-12-07 09:00", "2026-12-08 09:00"},
		{"weekdays skip the weekend", Schedule{Repeat: RepeatWeekdays, At: "09:00"}, "2026-12-04 10:00", "2026-12-07 09:00"},
		{"weekly picks the next chosen day", Schedule{Repeat: RepeatWeekly, At: "18:30", Days: []int{2, 4}}, "2026-12-08 19:00", "2026-12-10 18:30"},
		{"hourly from the anchor", Schedule{Repeat: RepeatHourly, At: "09:00", Every: 3}, "2026-12-07 10:30", "2026-12-07 12:00"},
		{"hourly before the anchor", Schedule{Repeat: RepeatHourly, At: "09:00", Every: 3}, "2026-12-07 08:00", "2026-12-07 09:00"},
		{"hourly past midnight", Schedule{Repeat: RepeatHourly, At: "09:00", Every: 3}, "2026-12-07 23:30", "2026-12-08 00:00"},
		{"daily across spring forward", Schedule{Repeat: RepeatDaily, At: "09:00"}, "2026-03-07 10:00", "2026-03-08 09:00"},
	}
	for _, c := range cases {
		got, ok := nextRun(c.x, at(c.after), ny)
		if !ok || !got.Equal(at(c.want)) {
			t.Errorf("%s: got %v %v, want %s", c.name, got.In(ny), ok, c.want)
		}
	}
	future := time.Now().Add(time.Hour).UTC().Format(time.RFC3339)
	if _, ok := nextRun(Schedule{Repeat: RepeatOnce, Start: future}, time.Now(), ny); !ok {
		t.Error("once in the future should run")
	}
	if _, ok := nextRun(Schedule{Repeat: RepeatOnce, Start: future}, time.Now().Add(2*time.Hour), ny); ok {
		t.Error("once in the past should not run again")
	}
}

func TestScheduleAPI(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	base := fmt.Sprintf("/api/projects/%d/schedules", p.ID)
	for name, body := range map[string]map[string]any{
		"no prompt":   {"agent": "lead", "repeat": "daily", "at": "09:00"},
		"bad agent":   {"agent": "ghost", "prompt": "hi", "repeat": "daily", "at": "09:00"},
		"bad time":    {"agent": "lead", "prompt": "hi", "repeat": "daily", "at": "25:00"},
		"no days":     {"agent": "lead", "prompt": "hi", "repeat": "weekly", "at": "09:00"},
		"past once":   {"agent": "lead", "prompt": "hi", "repeat": "once", "start": time.Now().Add(-time.Hour).UTC().Format(time.RFC3339)},
		"bad repeat":  {"agent": "lead", "prompt": "hi", "repeat": "monthly", "at": "09:00"},
		"zero hourly": {"agent": "lead", "prompt": "hi", "repeat": "hourly", "at": "09:00", "every": 0},
		"far future":  {"agent": "lead", "prompt": "hi", "repeat": "once", "start": time.Now().AddDate(2, 0, 0).UTC().Format(time.RFC3339)},
	} {
		if r := do(t, h, "POST", base, body); r.Code != http.StatusBadRequest {
			t.Errorf("%s: %d %s", name, r.Code, r.Body)
		}
	}
	var x Schedule
	do(t, h, "POST", base, map[string]any{"agent": "lead", "prompt": "  Summarize   the board  ", "repeat": "weekdays", "at": "09:00"}).json(t, &x)
	if x.ID == 0 || x.Title != "Summarize the board" || x.Prompt != "Summarize   the board" || x.NextAt == "" {
		t.Fatalf("created %+v", x)
	}
	next, _ := time.Parse(time.RFC3339, x.NextAt)
	if !next.After(time.Now()) {
		t.Fatalf("next run in the past: %s", x.NextAt)
	}
	body := map[string]any{"title": "Morning summary", "agent": "pm", "prompt": "Summarize", "repeat": "weekly", "at": "08:15", "days": []int{1, 1, 3, 9}, "paused": true}
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", x.ID), body).json(t, &x)
	if x.Title != "Morning summary" || x.Agent != "pm" || !x.Paused || x.NextAt != "" || fmt.Sprint(x.Days) != "[1 3]" {
		t.Fatalf("paused %+v", x)
	}
	body["paused"] = false
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", x.ID), body).json(t, &x)
	if x.Paused || x.NextAt == "" {
		t.Fatalf("resumed %+v", x)
	}
	other := mustProject(t, a.store, "Other")
	theirs, _ := a.store.CreateSession(other.ID, "Theirs", "lead", nil)
	mine, _ := a.store.CreateSession(p.ID, "Mine", "lead", nil)
	if r := do(t, h, "POST", base, map[string]any{"agent": "lead", "prompt": "hi", "repeat": "daily", "at": "09:00", "session_id": theirs.ID}); r.Code != http.StatusBadRequest {
		t.Fatalf("chat from another project: %d", r.Code)
	}
	var linked Schedule
	do(t, h, "POST", base, map[string]any{"agent": "lead", "prompt": "hi", "repeat": "daily", "at": "09:00", "session_id": mine.ID}).json(t, &linked)
	if linked.SessionID == nil || *linked.SessionID != mine.ID {
		t.Fatalf("linked %+v", linked)
	}
	do(t, h, "DELETE", fmt.Sprintf("/api/schedules/%d", linked.ID), nil)
	var list []Schedule
	do(t, h, "GET", base, nil).json(t, &list)
	if len(list) != 1 || list[0].ID != x.ID {
		t.Fatalf("list %+v", list)
	}
	if r := do(t, h, "GET", "/api/projects/999/schedules", nil); r.Code != http.StatusNotFound {
		t.Fatalf("missing project: %d", r.Code)
	}
	if err := a.store.DeleteProject(p.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := a.store.Schedule(x.ID); err != ErrNotFound {
		t.Fatalf("schedule kept after project delete: %v", err)
	}
}

func waitScheduleRun(t *testing.T, s *Store, id int64) ScheduleRun {
	t.Helper()
	for i := 0; i < 100; i++ {
		runs, _ := s.ScheduleRuns(id, 1)
		if len(runs) == 1 && runs[0].Status != SchedRunning {
			return runs[0]
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatal("schedule run did not finish")
	return ScheduleRun{}
}

func TestFireSchedules(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"system","session_id":"fake-s"}'
echo '{"type":"result","session_id":"fake-s","result":"All quiet.","total_cost_usd":0.25}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	x, err := cleanSchedule(Schedule{Agent: "lead", Prompt: "Check the board", Repeat: RepeatDaily, At: "09:00"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	due := time.Now().Add(-time.Minute).UTC().Format(time.RFC3339)
	_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, due, x.ID)

	a.fireSchedules(time.Now())
	r := waitScheduleRun(t, a.store, x.ID)
	if r.Status != SchedRan || r.SessionID == nil || r.CostUSD != 0.25 {
		t.Fatalf("run %+v", r)
	}
	got, _ := a.store.Schedule(x.ID)
	if got.SessionID == nil || *got.SessionID != *r.SessionID || got.NextAt == due || got.WeekRuns != 1 || got.WeekCost != 0.25 {
		t.Fatalf("after run %+v", got)
	}
	ms, _ := a.store.Messages(*r.SessionID)
	if len(ms) < 2 || ms[0].Content != "Check the board" {
		t.Fatalf("messages %+v", ms)
	}

	a.fireSchedules(time.Now())
	if runs, _ := a.store.ScheduleRuns(x.ID, 10); len(runs) != 1 {
		t.Fatalf("fired twice: %+v", runs)
	}

	late := time.Now().Add(-13 * time.Hour).UTC().Format(time.RFC3339)
	_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, late, x.ID)
	a.fireSchedules(time.Now())
	runs, _ := a.store.ScheduleRuns(x.ID, 10)
	if len(runs) != 2 || runs[0].Status != SchedMissed {
		t.Fatalf("missed %+v", runs)
	}

	schedBusy.Store(x.ID, true)
	a.runSchedule(got, now())
	schedBusy.Delete(x.ID)
	runs, _ = a.store.ScheduleRuns(x.ID, 1)
	if runs[0].Status != SchedSkipped {
		t.Fatalf("overlap not skipped %+v", runs[0])
	}

	fresh := got
	fresh.Fresh = true
	a.runSchedule(fresh, now())
	r2 := waitScheduleRun(t, a.store, x.ID)
	if r2.SessionID == nil || *r2.SessionID == *r.SessionID {
		t.Fatalf("fresh run reused the chat %+v", r2)
	}
}

func TestScheduleSafety(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","session_id":"fake-t","result":"ok","total_cost_usd":0.01}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	x, _ := cleanSchedule(Schedule{Agent: "lead", Prompt: "Check", Repeat: RepeatDaily, At: "09:00"}, time.Now())
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	a.runSchedule(x, now())
	r := waitScheduleRun(t, a.store, x.ID)
	if r.Status != SchedRan {
		t.Fatalf("first run %+v", r)
	}
	if err := a.store.DeleteSession(*r.SessionID); err != nil {
		t.Fatal(err)
	}
	got, _ := a.store.Schedule(x.ID)
	runs, _ := a.store.ScheduleRuns(x.ID, 1)
	if !got.Paused || got.NextAt != "" || len(runs) != 1 || runs[0].Status != SchedFailed || runs[0].Error != chatGoneMsg {
		t.Fatalf("deleted chat should pause: runs %+v schedule %+v", runs, got)
	}
	var resumed Schedule
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", x.ID), map[string]any{"title": "Check", "agent": "lead", "prompt": "Check", "repeat": "daily", "at": "09:00"}).json(t, &resumed)
	a.runSchedule(resumed, now())
	r = waitScheduleRun(t, a.store, x.ID)
	if r.Status != SchedRan || r.SessionID == nil {
		t.Fatalf("resume should post to a new chat: %+v", r)
	}

	fr, _ := cleanSchedule(Schedule{Agent: "lead", Prompt: "Fresh", Repeat: RepeatDaily, At: "09:00", Fresh: true}, time.Now())
	fr.ProjectID = p.ID
	fr, _ = a.store.CreateSchedule(fr)
	a.runSchedule(fr, now())
	waitScheduleRun(t, a.store, fr.ID)
	var linked Schedule
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", fr.ID), map[string]any{"title": "Fresh", "agent": "lead", "prompt": "Fresh", "repeat": "daily", "at": "09:00", "fresh": false}).json(t, &linked)
	a.runSchedule(linked, now())
	if r := waitScheduleRun(t, a.store, fr.ID); r.Status != SchedRan {
		t.Fatalf("fresh to same-chat switch should run, got %+v", r)
	}

	y, _ := cleanSchedule(Schedule{Agent: "lead", Prompt: "Due", Repeat: RepeatDaily, At: "09:00"}, time.Now())
	y.ProjectID = p.ID
	y, _ = a.store.CreateSchedule(y)
	due := time.Now().Add(-5 * time.Second).UTC().Format(time.RFC3339)
	_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, due, y.ID)
	var saved Schedule
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", y.ID), map[string]any{"title": "Renamed", "agent": "lead", "prompt": "Due", "repeat": "daily", "at": "09:00"}).json(t, &saved)
	if saved.NextAt != due || saved.Title != "Renamed" {
		t.Fatalf("edit dropped the due run: %+v", saved)
	}
	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", y.ID), map[string]any{"title": "Renamed", "agent": "lead", "prompt": "Due", "repeat": "daily", "at": "18:00"}).json(t, &saved)
	if saved.NextAt == due {
		t.Fatalf("a new time should replace the due run: %+v", saved)
	}

	for i := 0; i < scheduleRunsKept+5; i++ {
		_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: y.ID, FiredAt: now(), Status: SchedMissed})
	}
	var n int
	_ = a.store.db.QueryRow(`SELECT COUNT(*) FROM schedule_runs WHERE schedule_id=?`, y.ID).Scan(&n)
	if n != scheduleRunsKept {
		t.Fatalf("kept %d runs", n)
	}
}

func TestScheduleRunCap(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","session_id":"fake-c","result":"ok","total_cost_usd":0.01}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	mk := func(late time.Duration) Schedule {
		x, _ := cleanSchedule(Schedule{Agent: "lead", Prompt: "Go", Repeat: RepeatDaily, At: "09:00"}, time.Now())
		x.ProjectID = p.ID
		x, _ = a.store.CreateSchedule(x)
		_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, time.Now().Add(-late).UTC().Format(time.RFC3339), x.ID)
		x, _ = a.store.Schedule(x.ID)
		return x
	}
	due, old := mk(time.Minute), mk(13*time.Hour)
	for i := int64(0); i < maxRuns; i++ {
		schedBusy.Store(-1-i, new(atomic.Int64))
	}
	t.Cleanup(func() {
		for i := int64(0); i < maxRuns; i++ {
			schedBusy.Delete(-1 - i)
		}
	})

	a.fireSchedules(time.Now())
	if r := waitScheduleRun(t, a.store, old.ID); r.Status != SchedMissed {
		t.Fatalf("late run should be recorded as missed even when full: %+v", r)
	}
	if runs, _ := a.store.ScheduleRuns(due.ID, 10); len(runs) != 0 {
		t.Fatalf("started while full: %+v", runs)
	}
	if got, _ := a.store.Schedule(due.ID); got.NextAt != due.NextAt {
		t.Fatalf("due run lost while full: %q -> %q", due.NextAt, got.NextAt)
	}

	for i := int64(0); i < maxRuns; i++ {
		schedBusy.Delete(-1 - i)
	}
	a.fireSchedules(time.Now())
	if r := waitScheduleRun(t, a.store, due.ID); r.Status != SchedRan {
		t.Fatalf("did not run once a slot freed: %+v", r)
	}

	slow := mk(time.Minute)
	schedBusy.Store(slow.ID, new(atomic.Int64))
	a.fireSchedules(time.Now())
	schedBusy.Delete(slow.ID)
	if r := waitScheduleRun(t, a.store, slow.ID); r.Status != SchedSkipped {
		t.Fatalf("overlapping fire should be skipped: %+v", r)
	}

	busy := new(atomic.Int64)
	busy.Store(12345)
	schedBusy.Store(int64(-99), busy)
	a.runner.mu.Lock()
	a.runner.runs[12345] = &RunState{SessionID: 12345}
	a.runner.mu.Unlock()
	t.Cleanup(func() {
		schedBusy.Delete(int64(-99))
		a.runner.mu.Lock()
		delete(a.runner.runs, 12345)
		a.runner.mu.Unlock()
	})
	if n := a.schedPending(); n != 0 {
		t.Fatalf("a started scheduled run is counted twice: pending %d", n)
	}
}

func TestScheduleBudget(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","session_id":"fake-b","result":"ok","total_cost_usd":0.40}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	url := fmt.Sprintf("/api/projects/%d/schedule-budget", p.ID)
	for _, v := range []any{-1, 20000} {
		if r := do(t, h, "PUT", url, map[string]any{"monthly_usd": v}); r.Code != http.StatusBadRequest {
			t.Fatalf("limit %v accepted: %d", v, r.Code)
		}
	}
	var b ScheduleBudget
	do(t, h, "PUT", url, map[string]any{"monthly_usd": 0.5}).json(t, &b)
	if b.MonthlyUSD != 0.5 || b.SpentUSD != 0 {
		t.Fatalf("budget %+v", b)
	}
	x, _ := cleanSchedule(Schedule{Agent: "lead", Prompt: "Go", Repeat: RepeatHourly, Every: 1, At: "00:00", Fresh: true}, time.Now())
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	fire := func() ScheduleRun {
		_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), x.ID)
		before, _ := a.store.ScheduleRuns(x.ID, 1)
		a.fireSchedules(time.Now())
		for i := 0; i < 100; i++ {
			runs, _ := a.store.ScheduleRuns(x.ID, 1)
			if len(runs) > 0 && (len(before) == 0 || runs[0].ID != before[0].ID) && runs[0].Status != SchedRunning {
				return runs[0]
			}
			time.Sleep(30 * time.Millisecond)
		}
		t.Fatal("no run recorded")
		return ScheduleRun{}
	}
	if r := fire(); r.Status != SchedRan {
		t.Fatalf("first run %+v", r)
	}
	if r := fire(); r.Status != SchedRan {
		t.Fatalf("second run under the limit %+v", r)
	}
	r := fire()
	if r.Status != SchedSkipped || !strings.Contains(r.Error, "$0.50 monthly limit") {
		t.Fatalf("limit not applied: %+v", r)
	}
	if got, _ := a.store.Schedule(x.ID); got.NextAt == "" || got.Paused {
		t.Fatalf("limit should skip, not stop: %+v", got)
	}
	do(t, h, "GET", url, nil).json(t, &b)
	if b.SpentUSD != 0.8 {
		t.Fatalf("spent %v", b.SpentUSD)
	}
	do(t, h, "PUT", url, map[string]any{"monthly_usd": 0}).json(t, &b)
	if r := fire(); r.Status != SchedRan {
		t.Fatalf("no limit should run: %+v", r)
	}
}

func TestScheduleTrial(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"result","session_id":"fake-t","result":"ok","total_cost_usd":0.05}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	var x Schedule
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/schedules", p.ID), map[string]any{"title": "Nightly", "agent": "qa", "prompt": "Check", "repeat": "daily", "at": "22:00", "trial": true}).json(t, &x)
	if !x.Trial || x.Fresh || x.NextAt == "" {
		t.Fatalf("created %+v", x)
	}

	a.runSchedule(x, now())
	waitScheduleRun(t, a.store, x.ID)
	if got, _ := a.store.Schedule(x.ID); !got.Trial || got.Paused {
		t.Fatalf("run now should not end the trial: %+v", got)
	}

	_, _ = a.store.db.Exec(`UPDATE schedules SET next_at=? WHERE id=?`, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), x.ID)
	a.fireSchedules(time.Now())
	var got Schedule
	for i := 0; i < 100; i++ {
		got, _ = a.store.Schedule(x.ID)
		if !got.Trial {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if got.Trial || !got.Paused || got.NextAt != "" {
		t.Fatalf("after the trial run the schedule should pause: %+v", got)
	}
	runs, _ := a.store.ScheduleRuns(x.ID, 1)
	if len(runs) != 1 || runs[0].Status != SchedRan || runs[0].SessionID == nil {
		t.Fatalf("trial run %+v", runs)
	}
	s, _ := a.store.Session(*runs[0].SessionID)
	if !strings.HasPrefix(s.Title, "Trial · Nightly") {
		t.Fatalf("trial chat title %q", s.Title)
	}
	if got.SessionID != nil && *got.SessionID == s.ID {
		t.Fatal("trial chat became the schedule's chat")
	}
}

func TestSchedulePostCard(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"assistant","session_id":"fake-c","message":{"content":[{"type":"text","text":"All 12 checks passed."}]}}'
echo '{"type":"result","session_id":"fake-c","result":"All 12 checks passed.","total_cost_usd":0.02}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	var x Schedule
	do(t, h, "POST", fmt.Sprintf("/api/projects/%d/schedules", p.ID), map[string]any{"title": "Nightly check", "agent": "qa", "prompt": "Check", "repeat": "daily", "at": "22:00", "post_card": true}).json(t, &x)
	if !x.PostCard {
		t.Fatalf("created %+v", x)
	}
	a.runSchedule(x, now())
	var runs []ScheduleRun
	for i := 0; i < 100; i++ {
		runs, _ = a.store.ScheduleRuns(x.ID, 1)
		if len(runs) == 1 && runs[0].CardID != nil {
			break
		}
		time.Sleep(30 * time.Millisecond)
	}
	if len(runs) != 1 || runs[0].CardID == nil {
		t.Fatalf("run did not post a card: %+v", runs)
	}
	c, err := a.store.Card(*runs[0].CardID)
	if err != nil || c.Column != "todo" || c.Origin != CardFromSchedule || !strings.HasPrefix(c.Title, "Nightly check · ") || !strings.Contains(c.Body, "All 12 checks passed.") {
		t.Fatalf("card %+v %v", c, err)
	}
	evs, _ := a.store.CardEvents(c.ID)
	if len(evs) == 0 || evs[0].Actor != "qa" {
		t.Fatalf("card events %+v", evs)
	}

	do(t, h, "PUT", fmt.Sprintf("/api/schedules/%d", x.ID), map[string]any{"title": "Nightly check", "agent": "qa", "prompt": "Check", "repeat": "daily", "at": "22:00", "post_card": false})
	x, _ = a.store.Schedule(x.ID)
	a.runSchedule(x, now())
	waitScheduleRun(t, a.store, x.ID)
	cards, _ := a.store.Cards(p.ID)
	if len(cards) != 1 {
		t.Fatalf("turned off, still posted: %d cards", len(cards))
	}
}

func TestScheduleTokenBudget(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	var b ScheduleBudget
	do(t, h, "PUT", fmt.Sprintf("/api/projects/%d/schedule-budget", p.ID), map[string]any{"monthly_tokens": 1_000_000}).json(t, &b)
	if b.MonthlyTokens != 1_000_000 || b.MonthlyUSD != 0 || b.reached() {
		t.Fatalf("budget %+v", b)
	}
	if r := do(t, h, "PUT", fmt.Sprintf("/api/projects/%d/schedule-budget", p.ID), map[string]any{"monthly_tokens": -1}); r.Code != 400 {
		t.Fatalf("negative limit: %d", r.Code)
	}
	x, _ := cleanSchedule(Schedule{Agent: "qa", Prompt: "Check", Repeat: RepeatDaily, At: "09:00"}, time.Now())
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: now(), Status: SchedRan, Tokens: 1_200_000})
	b = a.store.scheduleBudget(p.ID, time.Now())
	if b.SpentTokens != 1_200_000 || !b.reached() || b.limitText() != "1.0M token" {
		t.Fatalf("after run %+v %q", b, b.limitText())
	}
}
