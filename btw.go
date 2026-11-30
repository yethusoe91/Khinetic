package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const btwPrompt = "This is a side question asked while you may still be working. Answer it briefly from what you already know in this conversation. You have no tools here, and this answer is not added to the main conversation."

var (
	btwMu   sync.Mutex
	btwBusy = map[int64]bool{}
)

var ErrBtwBusy = errors.New("a side question is already being answered in this chat")

type btwResult struct {
	Q    string  `json:"q"`
	A    string  `json:"a"`
	Cost float64 `json:"cost_usd"`
}

func (r *Runner) Side(ctx context.Context, s Session, question string) (btwResult, error) {
	out := btwResult{Q: question}
	btwMu.Lock()
	if btwBusy[s.ID] {
		btwMu.Unlock()
		return out, ErrBtwBusy
	}
	btwBusy[s.ID] = true
	btwMu.Unlock()
	defer func() {
		btwMu.Lock()
		delete(btwBusy, s.ID)
		btwMu.Unlock()
	}()
	if fresh, err := r.store.Session(s.ID); err == nil {
		s = fresh
	}
	p, err := r.store.Project(s.ProjectID)
	if err != nil {
		return out, err
	}
	bin := findClaude()
	if bin == "" {
		return out, errors.New("claude CLI not found")
	}
	dir, err := r.workDir(p)
	if err != nil {
		return out, err
	}
	args := []string{"-p", "--output-format", "json", "--tools", "", "--strict-mcp-config", "--setting-sources", "project,local",
		"--no-session-persistence", "--append-system-prompt", btwPrompt}
	if p.Model != "" {
		args = append(args, "--model", p.Model)
	}
	if s.ClaudeID != "" {
		args = append(args, "--resume", s.ClaudeID, "--fork-session")
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = claudeEnv()
	killGroup(cmd)
	cmd.Stdin = strings.NewReader(question)
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	runID, err := r.store.StartSideRun(s)
	if err != nil {
		return out, err
	}
	raw, err := cmd.Output()
	var ev streamEvent
	if jerr := json.Unmarshal(raw, &ev); jerr != nil && err == nil {
		err = fmt.Errorf("unexpected reply from claude: %w", jerr)
	}
	usage := ev.usage()
	switch {
	case err != nil:
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = err.Error()
		}
		_ = r.store.FinishRun(runID, RunError, msg, usage)
		return out, errors.New(msg)
	case ev.IsError:
		_ = r.store.FinishRun(runID, RunError, ev.Result, usage)
		return out, errors.New(ev.Result)
	}
	_ = r.store.FinishRun(runID, RunOK, "", usage)
	out.A, out.Cost = strings.TrimSpace(ev.Result), usage.CostUSD
	return out, nil
}

func (a *App) btw(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	s, err := a.store.Session(id)
	if err != nil {
		fail(w, err)
		return
	}
	var body struct {
		Text string `json:"text"`
	}
	if err := decode(r, &body); err != nil || strings.TrimSpace(body.Text) == "" {
		badBody(w, err, "question required")
		return
	}
	res, err := a.runner.Side(detach(r), s, strings.TrimSpace(body.Text))
	if err != nil {
		if errors.Is(err, ErrBtwBusy) {
			http.Error(w, err.Error(), http.StatusConflict)
			return
		}
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	raw, _ := json.Marshal(res)
	if _, err := a.store.AddMessage(s.ID, "btw", string(raw)); err != nil {
		fail(w, err)
		return
	}
	a.events.Publish(s.ProjectID)
	writeJSON(w, res)
}
