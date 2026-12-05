package main

import (
	"testing"
	"time"
)

func TestProjectDaySpend(t *testing.T) {
	s := newTestStore(t)
	p, _ := s.SaveProject(Project{Name: "P"})
	other, _ := s.SaveProject(Project{Name: "Other"})
	loc := time.FixedZone("UTC+7", 7*3600)
	at := time.Date(2026, 12, 7, 10, 0, 0, 0, loc)
	ts := func(d, h int) string {
		return time.Date(2026, 12, 7+d, h, 0, 0, 0, loc).UTC().Format(time.RFC3339)
	}
	run := func(pid int64, started string, cost float64) {
		_, _ = s.db.Exec(`INSERT INTO runs(project_id,agent,status,cost_usd,started_at) VALUES(?,?,?,?,?)`, pid, "lead", RunOK, cost, started)
	}
	run(p.ID, ts(0, 1), 0.50)
	run(p.ID, ts(0, 9), 0.25)
	run(p.ID, ts(-1, 23), 1.00)
	run(p.ID, ts(-7, 12), 9)
	run(other.ID, ts(0, 9), 5)
	x, _ := cleanSchedule(Schedule{Agent: "qa", Prompt: "Check", Repeat: RepeatDaily, At: "09:00"}, at)
	x.ProjectID = p.ID
	x, _ = s.CreateSchedule(x)
	_, _ = s.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: ts(0, 9), Status: SchedRan, CostUSD: 0.25})
	_, _ = s.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: ts(0, 8), Status: SchedSkipped})

	days, err := s.projectDaySpend(p.ID, at)
	if err != nil {
		t.Fatal(err)
	}
	if len(days) != spendDays || days[0].Day != "2026-12-01" || days[6].Day != "2026-12-07" {
		t.Fatalf("days %+v", days)
	}
	today, yesterday := days[6], days[5]
	if today.ChatUSD != 0.50 || today.SchedUSD != 0.25 || today.Runs != 1 || today.SchedRuns != 1 {
		t.Fatalf("today %+v", today)
	}
	if yesterday.ChatUSD != 1.00 || yesterday.SchedUSD != 0 {
		t.Fatalf("a run at 23:00 local belongs to that day: %+v", yesterday)
	}
	total := 0.0
	for _, d := range days {
		total += d.ChatUSD + d.SchedUSD
	}
	if total != 1.75 {
		t.Fatalf("total %v, want 1.75 (old run and other project excluded)", total)
	}
}
