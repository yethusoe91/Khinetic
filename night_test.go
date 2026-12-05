package main

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestNightDigest(t *testing.T) {
	a := newTestApp(t)
	var mu sync.Mutex
	var got []string
	a.desktop = func(title, body string) { mu.Lock(); got = append(got, title+" | "+body); mu.Unlock() }
	p := mustProject(t, a.store, "Shop")
	x, _ := cleanSchedule(Schedule{Agent: "qa", Prompt: "Check", Repeat: RepeatDaily, At: "22:00"}, time.Now())
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	loc := time.Local
	day := time.Date(2026, 12, 7, 0, 0, 0, 0, loc)
	at := func(d, h int) string {
		return day.AddDate(0, 0, d).Add(time.Duration(h) * time.Hour).UTC().Format(time.RFC3339)
	}
	for _, r := range []ScheduleRun{
		{FiredAt: at(-1, 22), Status: SchedRan, CostUSD: 0.30, Tokens: 1_540_000},
		{FiredAt: at(0, 3), Status: SchedFailed},
		{FiredAt: at(-1, 12), Status: SchedRan, CostUSD: 5},
		{FiredAt: at(0, 9), Status: SchedRan, CostUSD: 5},
	} {
		r.ScheduleID = x.ID
		_, _ = a.store.addScheduleRun(r)
	}
	nn := &nightNotes{last: day.Add(-time.Hour)}
	a.maybeNightDigest(nn, day.Add(7*time.Hour))
	a.maybeNightDigest(nn, day.Add(8*time.Hour+time.Minute))
	a.maybeNightDigest(nn, day.Add(9*time.Hour))
	time.Sleep(50 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 1 {
		t.Fatalf("want one digest, got %q", got)
	}
	if !strings.HasPrefix(got[0], "Overnight: 2 scheduled runs | 1 ran · 1 failed · 1.5M tokens · Shop") {
		t.Fatalf("digest %q", got[0])
	}

	if !inQuietHours(day.Add(23*time.Hour)) || !inQuietHours(day.Add(7*time.Hour)) || inQuietHours(day.Add(8*time.Hour)) || inQuietHours(day.Add(19*time.Hour)) {
		t.Fatal("quiet hours should be 20:00 to 08:00")
	}
}
