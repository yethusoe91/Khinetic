package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

const maxBody = 1 << 20

func limitBody(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Body != nil {
			n := int64(maxBody)
			if r.Method == http.MethodPost && strings.HasSuffix(r.URL.Path, "/attachments") {
				n = maxUpload + 1
			}
			if r.Method == http.MethodPost && r.URL.Path == importRoute {
				n = maxImport + 1
			}
			r.Body = http.MaxBytesReader(w, r.Body, n)
		}
		h.ServeHTTP(w, r)
	})
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, ErrNotFound), errors.Is(err, os.ErrNotExist):
		code = http.StatusNotFound
	case errors.Is(err, ErrInvalid):
		code = http.StatusBadRequest
	case errors.Is(err, ErrBusy), errors.Is(err, ErrTooMany), errors.Is(err, ErrCardBusy), errors.Is(err, ErrPadFull):
		code = http.StatusConflict
	}
	http.Error(w, err.Error(), code)
}

func bad(w http.ResponseWriter, msg string) { http.Error(w, msg, http.StatusBadRequest) }

func badBody(w http.ResponseWriter, err error, msg string) {
	var tooBig *http.MaxBytesError
	if errors.As(err, &tooBig) {
		http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
		return
	}
	bad(w, msg)
}

func pathID(r *http.Request, k string) (int64, bool) {
	n, err := strconv.ParseInt(r.PathValue(k), 10, 64)
	return n, err == nil
}

func decode(r *http.Request, v any) error {
	return json.NewDecoder(r.Body).Decode(v)
}

func (a *App) apiRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/meta", a.meta)
	mux.HandleFunc("GET /api/api-key", a.apiKeyStatus)
	mux.HandleFunc("PUT /api/api-key", a.setAPIKey)
	mux.HandleFunc("DELETE /api/api-key", a.deleteAPIKey)
	mux.HandleFunc("PUT /api/api-key/mode", a.setKeyMode)
	mux.HandleFunc("GET /api/chrome-browser", a.chromeBrowserStatus)
	mux.HandleFunc("DELETE /api/chrome-browser", a.forgetChromeBrowser)
	mux.HandleFunc("GET /api/floor", a.floor)
	a.updateRoutes(mux)
	mux.HandleFunc("GET /api/digest", a.digest)
	mux.HandleFunc("GET /api/metrics", a.metrics)
	a.templateRoutes(mux)
	a.agentRoutes(mux)
	a.cardActivityRoutes(mux)
	a.activityRoutes(mux)
	mux.HandleFunc("GET /api/events", a.sse)

	mux.HandleFunc("GET /api/projects", func(w http.ResponseWriter, r *http.Request) {
		ps, err := a.store.Projects()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, ps)
	})
	mux.HandleFunc("POST /api/projects", a.saveProject)
	mux.HandleFunc("PUT /api/projects/{id}", a.saveProject)
	mux.HandleFunc("DELETE /api/projects/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if err := a.store.DeleteProject(id); err != nil {
			fail(w, err)
			return
		}
		a.trashProjectFiles(id)
		a.removeAttachmentFiles(id, 0)
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/projects/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		ss, err := a.store.Sessions(id)
		if err != nil {
			fail(w, err)
			return
		}
		for i := range ss {
			ss[i].Running = a.runner.Running(ss[i].ID)
		}
		writeJSON(w, ss)
	})
	mux.HandleFunc("POST /api/projects/{id}/sessions", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Agent string `json:"agent"`
		}
		if _, err := a.store.Project(id); err != nil {
			fail(w, err)
			return
		}
		_ = decode(r, &in)
		s, err := a.store.CreateSession(id, "New chat", persona(in.Agent).Key, nil)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("PATCH /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Title  string  `json:"title"`
			Pinned *bool   `json:"pinned"`
			Icon   *string `json:"icon"`
		}
		if err := decode(r, &in); err != nil || (strings.TrimSpace(in.Title) == "" && in.Pinned == nil && in.Icon == nil) {
			badBody(w, err, "title, pinned or icon required")
			return
		}
		if in.Icon != nil {
			icon, ok := chatIconValue(*in.Icon)
			if !ok {
				bad(w, "icon must be one emoji")
				return
			}
			if err := a.store.SetSessionIcon(id, icon); err != nil {
				fail(w, err)
				return
			}
		}
		if in.Pinned != nil {
			if err := a.store.PinSession(id, *in.Pinned); err != nil {
				fail(w, err)
				return
			}
		}
		if t := strings.TrimSpace(in.Title); t != "" {
			if err := a.store.UpdateSession(id, t, ""); err != nil {
				fail(w, err)
				return
			}
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("DELETE /api/sessions/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		a.runner.Stop(id)
		s, err := a.store.Session(id)
		if err == nil {
			err = a.store.DeleteSession(id)
		}
		if err != nil {
			fail(w, err)
			return
		}
		a.removeAttachmentFiles(s.ProjectID, s.ID)
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/sessions/{id}/messages", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		ms, err := a.store.Messages(id)
		if err != nil {
			fail(w, err)
			return
		}
		running := false
		for _, x := range a.runner.Active() {
			if x.SessionID == id {
				running = true
			}
		}
		u, err := a.store.SessionUsage(id)
		if err != nil {
			fail(w, err)
			return
		}
		queued, err := a.store.Queued(id)
		if err != nil {
			fail(w, err)
			return
		}
		if len(queued) > 0 && !running {
			go a.drainQueue(id)
		}
		writeJSON(w, map[string]any{"messages": ms, "running": running, "usage": u, "pending": a.runner.Pending(id), "queued": queued})
	})
	mux.HandleFunc("POST /api/sessions/{id}/messages", a.chat)
	a.queueRoutes(mux)
	mux.HandleFunc("POST /api/sessions/{id}/proposals/{msg}", a.acceptProposal)
	mux.HandleFunc("POST /api/sessions/{id}/stop", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		writeJSON(w, map[string]bool{"stopped": a.runner.Stop(id)})
	})

	mux.HandleFunc("GET /api/projects/{id}/cards", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		cs, err := a.cardsWithRuns(id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, cs)
	})
	mux.HandleFunc("POST /api/cards/{id}/run", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		c, err := a.store.Card(id)
		if err != nil {
			fail(w, err)
			return
		}
		var in struct {
			Agent string `json:"agent"`
		}
		_ = decode(r, &in)
		s, err := a.startTask(c, persona(in.Agent).Key)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("POST /api/projects/{id}/cards", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var c Card
		if err := decode(r, &c); err != nil || strings.TrimSpace(c.Title) == "" {
			badBody(w, err, "title required")
			return
		}
		if _, err := a.store.Project(id); err != nil {
			fail(w, err)
			return
		}
		c.ID, c.ProjectID, c.By, c.FromChat = 0, id, "you", nil
		c, err := a.store.SaveCard(c)
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(id)
		writeJSON(w, c)
	})
	mux.HandleFunc("PUT /api/cards/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		cur, err := a.store.Card(id)
		if err != nil {
			fail(w, err)
			return
		}
		var in struct {
			Card
			RunAgent *string `json:"run_agent"`
		}
		if err := decode(r, &in); err != nil || strings.TrimSpace(in.Title) == "" {
			badBody(w, err, "title required")
			return
		}
		c := in.Card
		c.ID, c.ProjectID, c.Position, c.Column, c.RunAgent = id, cur.ProjectID, cur.Position, cur.Column, cur.RunAgent
		if in.RunAgent != nil {
			c.RunAgent = *in.RunAgent
		}
		c.By = "you"
		c, err = a.store.SaveCard(c)
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(c.ProjectID)
		writeJSON(w, c)
	})
	mux.HandleFunc("POST /api/cards/{id}/review", a.reviewCard)
	mux.HandleFunc("POST /api/cards/{id}/move", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Column   string `json:"column"`
			Position int    `json:"position"`
		}
		if err := decode(r, &in); err != nil {
			badBody(w, err, "invalid JSON body")
			return
		}
		c, err := a.store.MoveCardBy(id, in.Column, in.Position, "you")
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(c.ProjectID)
		writeJSON(w, c)
	})
	mux.HandleFunc("DELETE /api/cards/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		c, err := a.store.Card(id)
		if err != nil {
			fail(w, err)
			return
		}
		if err := a.store.DeleteCard(id); err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(c.ProjectID)
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/projects/{id}/memories", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		ms, err := a.store.Memories(id, r.URL.Query().Get("q"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, ms)
	})
	mux.HandleFunc("POST /api/projects/{id}/memories", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Content string `json:"content"`
			Tags    string `json:"tags"`
			Global  bool   `json:"global"`
		}
		if err := decode(r, &in); err != nil || strings.TrimSpace(in.Content) == "" {
			badBody(w, err, "content required")
			return
		}
		var scope *int64
		if !in.Global {
			scope = &id
		}
		m, err := a.store.AddMemory(scope, strings.TrimSpace(in.Content), strings.TrimSpace(in.Tags))
		if err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(id)
		writeJSON(w, m)
	})
	mux.HandleFunc("DELETE /api/memories/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		if err := a.store.DeleteMemory(id); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})

	mux.HandleFunc("GET /api/projects/{id}/artifacts", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		xs, err := a.store.Artifacts(id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, xs)
	})
	mux.HandleFunc("GET /api/artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		x, err := a.store.Artifact(id)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, x)
	})
	mux.HandleFunc("PATCH /api/artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		var in struct {
			Title string `json:"title"`
		}
		if err := decode(r, &in); err != nil {
			badBody(w, err, "bad json")
			return
		}
		x, err := a.store.Artifact(id)
		if err != nil {
			fail(w, err)
			return
		}
		x.Title = in.Title
		if x, err = a.store.SaveArtifact(x); err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(x.ProjectID)
		x.Content = ""
		writeJSON(w, x)
	})
	mux.HandleFunc("DELETE /api/artifacts/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		x, err := a.store.Artifact(id)
		if err != nil {
			fail(w, err)
			return
		}
		if err := a.store.DeleteArtifact(id); err != nil {
			fail(w, err)
			return
		}
		a.events.Publish(x.ProjectID)
		writeJSON(w, map[string]bool{"ok": true})
	})
	mux.HandleFunc("GET /api/artifacts/{id}/raw", a.artifactRaw)

	mux.HandleFunc("POST /api/pick-folder", a.chooseFolder)
	global := func(*http.Request) (Skills, error) { return a.skills, nil }
	a.skillRoutes(mux, "/api/skills", global)
	a.runRoutes(mux)
	a.notifyRoutes(mux)
	a.stickyRoutes(mux)
	a.scheduleRoutes(mux)
	a.backupRoutes(mux)
	a.exportRoutes(mux)
	a.backupSettingsRoutes(mux)
	a.statusRoutes(mux)
	mux.HandleFunc("GET /api/search", a.search)
	mux.HandleFunc("POST /api/sessions/{id}/attachments", a.uploadAttachment)
	mux.HandleFunc("GET /api/attachments/{id}", a.serveAttachment)
	a.skillRoutes(mux, "/api/projects/{id}/skills", a.projectSkillsFor)
}

func (a *App) projectSkillsFor(r *http.Request) (Skills, error) {
	id, ok := pathID(r, "id")
	if !ok {
		return Skills{}, ErrNotFound
	}
	if _, err := a.store.Project(id); err != nil {
		return Skills{}, err
	}
	return projectSkills(a.runner.dataDir, id), nil
}

func (a *App) skillRoutes(mux *http.ServeMux, prefix string, pick func(*http.Request) (Skills, error)) {
	a.importRoutes(mux, prefix, pick)
	mux.HandleFunc("GET "+prefix, func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		ss, err := sk.List()
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]any{"dir": sk.dir, "skills": ss})
	})
	mux.HandleFunc("GET "+prefix+"/{name}", func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		s, err := sk.Get(r.PathValue("name"))
		if errors.Is(err, os.ErrNotExist) {
			err = ErrNotFound
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("PUT "+prefix+"/{name}", func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		var s Skill
		if err := decode(r, &s); err != nil {
			badBody(w, err, "invalid JSON body")
			return
		}
		s.Name = r.PathValue("name")
		s, err = sk.Save(s)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, s)
	})
	mux.HandleFunc("DELETE "+prefix+"/{name}", func(w http.ResponseWriter, r *http.Request) {
		sk, err := pick(r)
		if err != nil {
			fail(w, err)
			return
		}
		if err := sk.Delete(r.PathValue("name")); err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, map[string]bool{"ok": true})
	})
}

func (a *App) meta(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, map[string]any{
		"personas":   Personas,
		"columns":    Columns,
		"kinds":      Kinds,
		"priorities": Priorities,
		"claude":     findClaude() != "",
		"permission": []string{"default", "acceptEdits", "plan", "bypassPermissions"},
		"models":     Models,
		"home":       homeDir(),
		"version":    version,
	})
}

var validModel = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:@\[\]/-]{0,127}$`)

func (a *App) saveProject(w http.ResponseWriter, r *http.Request) {
	var p Project
	if err := decode(r, &p); err != nil || strings.TrimSpace(p.Name) == "" {
		badBody(w, err, "name required")
		return
	}
	p.ID = 0
	if id, ok := pathID(r, "id"); ok {
		p.ID = id
	}
	p.Name, p.Dir = strings.TrimSpace(p.Name), strings.TrimSpace(p.Dir)
	switch p.PermissionMode {
	case "", "default", "acceptEdits", "plan", "bypassPermissions":
	default:
		bad(w, "unknown permission mode")
		return
	}
	if p.ChromeMode != "" && p.ChromeMode != chromeMine && p.ChromeMode != chromeTest {
		bad(w, "unknown Chrome mode")
		return
	}
	if p.DefaultAgent != "" && persona(p.DefaultAgent).Key != p.DefaultAgent {
		bad(w, "unknown default agent")
		return
	}
	p.Model = strings.TrimSpace(p.Model)
	if p.Model != "" && !validModel.MatchString(p.Model) {
		bad(w, "model must be a Claude model name or alias, like opus or claude-opus-5-5")
		return
	}
	if p.Dir != "" {
		if st, err := os.Stat(expandHome(p.Dir)); err != nil || !st.IsDir() {
			bad(w, "folder "+p.Dir+" does not exist")
			return
		}
	}
	p, err := a.store.SaveProject(p)
	if err != nil {
		fail(w, err)
		return
	}
	writeJSON(w, p)
}

type floorAgent struct {
	SessionID int64  `json:"session_id"`
	ProjectID int64  `json:"project_id"`
	Title     string `json:"title"`
	Agent     string `json:"agent"`
	Icon      string `json:"icon"`
	State     string `json:"state"`
	Activity  string `json:"activity"`
	Seconds   int    `json:"seconds"`
	UpdatedAt string `json:"updated_at"`
}

func newFloorAgent(s Session, active map[int64]RunState) floorAgent {
	fa := floorAgent{SessionID: s.ID, ProjectID: s.ProjectID, Title: s.Title, Agent: s.Agent, Icon: s.Icon, State: "idle", UpdatedAt: s.UpdatedAt}
	if st, running := active[s.ID]; running {
		fa.State, fa.Activity, fa.Seconds = "working", st.Activity, int(time.Since(st.StartedAt).Seconds())
	}
	return fa
}

func (a *App) floor(w http.ResponseWriter, r *http.Request) {
	ps, err := a.store.Projects()
	if err != nil {
		fail(w, err)
		return
	}
	active := map[int64]RunState{}
	for _, x := range a.runner.Active() {
		active[x.SessionID] = x
	}
	type room struct {
		Project
		Agents []floorAgent   `json:"agents"`
		Chats  []floorAgent   `json:"chats"`
		Counts map[string]int `json:"counts"`
	}
	out := []room{}
	cutoff := time.Now().Add(-72 * time.Hour).UTC().Format(time.RFC3339)
	for _, p := range ps {
		rm := room{Project: p, Agents: []floorAgent{}, Chats: []floorAgent{}, Counts: map[string]int{}}
		ss, _ := a.store.RecentSessions(p.ID, cutoff, 6, false)
		seen := map[int64]bool{}
		for _, s := range ss {
			seen[s.ID] = true
		}
		for id := range active {
			if seen[id] {
				continue
			}
			if s, err := a.store.Session(id); err == nil && s.ProjectID == p.ID {
				ss = append(ss, s)
			}
		}
		sort.SliceStable(ss, func(i, j int) bool { return ss[i].UpdatedAt > ss[j].UpdatedAt })
		for _, s := range ss {
			rm.Agents = append(rm.Agents, newFloorAgent(s, active))
		}
		mains, _ := a.store.RecentSessions(p.ID, cutoff, 4, true)
		for _, s := range mains {
			rm.Chats = append(rm.Chats, newFloorAgent(s, active))
		}
		if counts, err := a.store.CardCounts(p.ID); err == nil {
			rm.Counts = counts
		}
		out = append(out, rm)
	}
	writeJSON(w, out)
}

func (a *App) sse(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch := a.events.Subscribe()
	defer a.events.Unsubscribe(ch)
	fmt.Fprint(w, ": hi\n\n")
	fl.Flush()
	tick := time.NewTicker(25 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case m, ok := <-ch:
			if !ok {
				return
			}
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", m.Event, m.Data)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

func (a *App) chat(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	s, err := a.store.Session(id)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Text        string  `json:"text"`
		Attachments []int64 `json:"attachments"`
	}
	if err := decode(r, &in); err != nil || (strings.TrimSpace(in.Text) == "" && len(in.Attachments) == 0) {
		badBody(w, err, "text required")
		return
	}
	run, err := a.buildInput(s, in.Text, in.Attachments)
	if err != nil {
		fail(w, err)
		return
	}
	fl, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.WriteHeader(http.StatusOK)
	fl.Flush()

	clientGone := r.Context().Done()
	gone := false
	emit := func(event string, data any) {
		if gone {
			return
		}
		select {
		case <-clientGone:
			gone = true
			return
		default:
		}
		b, _ := json.Marshal(data)
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
		fl.Flush()
	}
	err = a.runner.RunInput(detach(r), s, run, emit)
	if err != nil {
		emit("error", map[string]string{"message": err.Error()})
	}
	emit("done", map[string]bool{"ok": err == nil})
}

func detach(r *http.Request) context.Context { return context.WithoutCancel(r.Context()) }

func (a *App) startTask(c Card, agent string) (Session, error) {
	return a.startTaskFrom(c, agent, 0)
}

func (a *App) startTaskFrom(c Card, agent string, chat int64) (Session, error) {
	if len(a.runner.Active()) >= maxRuns {
		return Session{}, ErrTooMany
	}
	for _, x := range a.runner.Active() {
		if s, err := a.store.Session(x.SessionID); err == nil && s.CardID != nil && *s.CardID == c.ID {
			return s, ErrCardBusy
		}
	}
	cardID := c.ID
	title := fmt.Sprintf("#%d %s", c.ID, c.Title)
	s, err := a.store.CreateSession(c.ProjectID, title, agent, &cardID)
	if err != nil {
		return s, err
	}
	if chat == 0 && c.FromChat != nil {
		chat = *c.FromChat
	}
	if parent := a.store.mainChat(c.ProjectID, chat); parent != 0 {
		if err := a.store.SetSessionParent(s.ID, parent); err != nil {
			_ = a.store.DeleteSession(s.ID)
			return s, err
		}
		s.ParentID = &parent
	}
	if c.Column == "todo" {
		_, _ = a.store.MoveCard(c.ID, "doing", 0)
	}
	err = a.runner.Background(s, taskPrompt(c), func(err error) {
		if err != nil {
			_, _ = a.store.AddMessage(s.ID, "error", err.Error())
		}
		a.events.Publish(c.ProjectID)
	})
	if err != nil {
		_ = a.store.DeleteSession(s.ID)
		if c.Column == "todo" {
			_, _ = a.store.MoveCard(c.ID, "todo", c.Position)
		}
		return s, err
	}
	a.events.Publish(c.ProjectID)
	return s, nil
}

func (a *App) cardsWithRuns(projectID int64) ([]Card, error) {
	cs, err := a.store.Cards(projectID)
	if err != nil {
		return nil, err
	}
	ss, err := a.store.Sessions(projectID)
	if err != nil {
		return nil, err
	}
	latest := map[int64]Session{}
	for i := len(ss) - 1; i >= 0; i-- {
		if ss[i].CardID != nil {
			latest[*ss[i].CardID] = ss[i]
		}
	}
	for i := range cs {
		if s, ok := latest[cs[i].ID]; ok {
			id := s.ID
			cs[i].SessionID, cs[i].Agent, cs[i].Running = &id, s.Agent, a.runner.Running(s.ID)
		}
	}
	return cs, nil
}

const artifactCSP = "sandbox allow-scripts allow-popups allow-modals allow-forms allow-downloads; default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; font-src data:; media-src data: blob:; form-action 'none'; base-uri 'none'; frame-ancestors 'self'"

var artifactTypes = map[string]struct{ mime, ext string }{
	"html":     {"text/html; charset=utf-8", "html"},
	"svg":      {"image/svg+xml", "svg"},
	"markdown": {"text/markdown; charset=utf-8", "md"},
}

func (a *App) artifactRaw(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	x, err := a.store.Artifact(id)
	if err != nil {
		fail(w, err)
		return
	}
	t := artifactTypes[x.Kind]
	w.Header().Set("Content-Type", t.mime)
	w.Header().Set("Content-Security-Policy", artifactCSP)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Cache-Control", "no-store")
	if r.URL.Query().Has("download") || x.Kind == "markdown" {
		w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.%s"`, fileSlug(x.Title, "artifact"), t.ext))
	}
	_, _ = io.WriteString(w, x.Content)
}

func (a *App) trashProjectFiles(id int64) {
	src := filepath.Dir(projectPluginDir(a.runner.dataDir, id))
	if _, err := os.Stat(src); err != nil {
		return
	}
	dst := filepath.Join(a.runner.dataDir, "trash", "projects", fmt.Sprintf("%d-deleted-%d", id, time.Now().Unix()))
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err == nil {
		_ = os.Rename(src, dst)
	}
}

func chatIconValue(raw string) (string, bool) {
	icon := strings.TrimSpace(raw)
	if icon == "" {
		return "", true
	}
	if len(icon) > 32 || utf8.RuneCountInString(icon) > 8 {
		return "", false
	}
	for _, r := range icon {
		if r < 0x80 || unicode.IsSpace(r) || unicode.IsControl(r) || (unicode.Is(unicode.Cf, r) && r != 0x200D) {
			return "", false
		}
	}
	return icon, true
}
