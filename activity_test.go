package main

import (
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestProjectActivity(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	other := mustProject(t, a.store, "Other")
	c := mustCard(t, a.store, p.ID, "Fix login", "todo")
	a.store.LogCard(c.ID, "moved", "qa", "todo>doing")
	mustCard(t, a.store, other.ID, "Not mine", "todo")
	s, _ := a.store.CreateSession(p.ID, "Morning check", "lead", nil)
	_, _ = a.store.db.Exec(`INSERT INTO runs(project_id,session_id,agent,status,cost_usd,started_at,ended_at) VALUES(?,?,?,?,?,?,?)`,
		p.ID, s.ID, "lead", RunOK, 0.12, time.Now().Add(-time.Minute).UTC().Format(time.RFC3339), time.Now().UTC().Format(time.RFC3339))
	_, _ = a.store.db.Exec(`INSERT INTO runs(project_id,session_id,agent,status,started_at,side) VALUES(?,?,?,?,?,1)`, p.ID, s.ID, "lead", RunOK, now())
	x, err := cleanSchedule(Schedule{Agent: "pm", Prompt: "Notes", Repeat: RepeatDaily, At: "09:00"}, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	x.ProjectID = p.ID
	x, _ = a.store.CreateSchedule(x)
	_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: time.Now().Add(-time.Hour).UTC().Format(time.RFC3339), Status: SchedMissed})
	_, _ = a.store.addScheduleRun(ScheduleRun{ScheduleID: x.ID, FiredAt: now(), Status: SchedRan})

	var got []Activity
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/activity", p.ID), nil).json(t, &got)
	kinds := map[string]int{}
	for _, e := range got {
		kinds[e.Type+":"+e.Kind]++
		if e.CardTitle == "Not mine" {
			t.Fatalf("other project leaked: %+v", e)
		}
	}
	if kinds["card:moved"] != 1 || kinds["run:ok"] != 1 || kinds["schedule:missed"] != 1 || kinds["schedule:ran"] != 0 {
		t.Fatalf("activity %v", kinds)
	}
	for i := 1; i < len(got); i++ {
		if got[i-1].At < got[i].At {
			t.Fatalf("not newest first: %v then %v", got[i-1].At, got[i].At)
		}
	}
	do(t, h, "GET", fmt.Sprintf("/api/projects/%d/activity?limit=1", p.ID), nil).json(t, &got)
	if len(got) != 1 {
		t.Fatalf("limit ignored: %d", len(got))
	}
	if r := do(t, h, "GET", "/api/projects/999/activity", nil); r.Code != http.StatusNotFound {
		t.Fatalf("missing project %d", r.Code)
	}
}
