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

func routeQuestion(text string) string {
	return "The user sent this while you keep working elsewhere:\n<message>" + text + "</message>\n\n" +
		"First word of your reply must be ASK or STEER.\n" +
		"STEER: the message tells you to do, change, add, skip, stop or prefer something. Reply only STEER.\n" +
		"ASK: it only asks a question or for status. Reply ASK, a newline, then a short answer from what you know. You have no tools here."
}

func routedAnswer(reply string) (string, bool) {
	r := strings.TrimLeft(strings.TrimSpace(reply), "*`_ ")
	if !strings.HasPrefix(strings.ToUpper(r), "ASK") {
		return "", false
	}
	answer := strings.TrimSpace(strings.TrimLeft(r[3:], "*`_:.- \n"))
	return answer, answer != ""
}

var (
	btwMu   sync.Mutex
	btwBusy = map[int64]bool{}
)

var ErrBtwBusy = errors.New("a side question is already being answered in this chat")

type btwResult struct {
	Q      string  `json:"q"`
	A      string  `json:"a"`
	Cost   float64 `json:"cost_usd"`
	Tokens int64   `json:"tokens"`
}

func (r *Runner) Side(ctx context.Context, s Session, question string) (btwResult, error) {
	return r.side(ctx, s, question, question)
}

func (r *Runner) side(ctx context.Context, s Session, question, input string) (btwResult, error) {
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
	mode, key := loadKeyMode(r.dataDir), loadAPIKey(r.dataDir)
	ev, err := r.sideOnce(ctx, s, bin, dir, args, input, runKey(mode, key, false))
	if err != nil && isUsageLimit(err.Error()) && mode == keyOnLimit && key != "" && ctx.Err() == nil {
		ev, err = r.sideOnce(ctx, s, bin, dir, args, input, key)
	}
	if err != nil {
		return out, err
	}
	usage := ev.usage()
	out.A, out.Cost, out.Tokens = strings.TrimSpace(ev.Result), usage.CostUSD, usage.Tokens()
	return out, nil
}

// sideOnce runs one side question with the given key ("" = Claude login) and
// records it as a side run.
func (r *Runner) sideOnce(ctx context.Context, s Session, bin, dir string, args []string, input, apiKey string) (streamEvent, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = claudeEnv(apiKey)
	killGroup(cmd)
	cmd.Stdin = strings.NewReader(input)
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 4096}
	runID, err := r.store.StartSideRun(s)
	if err != nil {
		return streamEvent{}, err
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
		if ev.IsError && ev.Result != "" {
			msg = ev.Result
		}
		_ = r.store.FinishRun(runID, RunError, msg, usage)
		return ev, errors.New(msg)
	case ev.IsError:
		_ = r.store.FinishRun(runID, RunError, ev.Result, usage)
		return ev, errors.New(ev.Result)
	}
	_ = r.store.FinishRun(runID, RunOK, "", usage)
	return ev, nil
}

func (a *App) answerAside(r *http.Request, s Session, text string) (btwResult, bool) {
	if fresh, err := a.store.Session(s.ID); err != nil || fresh.ClaudeID == "" {
		return btwResult{}, false
	}
	res, err := a.runner.side(detach(r), s, text, routeQuestion(text))
	if err != nil {
		return btwResult{}, false
	}
	answer, ok := routedAnswer(res.A)
	if !ok {
		return btwResult{}, false
	}
	res.A = answer
	raw, _ := json.Marshal(res)
	if _, err := a.store.AddMessage(s.ID, "btw", string(raw)); err != nil {
		return btwResult{}, false
	}
	a.events.Publish(s.ProjectID)
	return res, true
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
