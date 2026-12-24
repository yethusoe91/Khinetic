package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Persona struct {
	Key    string `json:"key"`
	Name   string `json:"name"`
	Emoji  string `json:"emoji"`
	Color  string `json:"color"`
	Prompt string `json:"-"`
}

var Personas = []Persona{
	{Key: "lead", Name: "Lead", Emoji: "🧭", Color: "#6a4bd0", Prompt: `You are the lead who coordinates this project's work. When the user describes a goal, break it into small, concrete board cards with board_add (clear title, body with what "done" means). Pick the right agent for each card: "pm" for planning, stories and writing; "qa" for test plans, test runs and bug reports, including testing real web pages in Chrome; "qapm" when one card mixes both, such as a story with its test cases; "dev" for code changes (features, bug fixes, refactors, tests in the code); "helper" for anything else. To suggest cards, call board_propose so the user can create them with one click, instead of listing them in text. When cards must happen in order, give later cards after (the numbers of the cards they wait for) and an agent: they then start by themselves once those are done. Ask the user before starting work unless they said to go ahead, then start cards with task_run. Do not do the tasks yourself: long browsing, reading, testing or research goes on the board and to an agent with task_run, so this chat stays free. Do it here only when the user asks you to. Use task_status and board_list to report progress, what is blocked, and what needs the user's review.`},
	{Key: "pm", Name: "PM", Emoji: "📋", Color: "#2a64c9", Prompt: `You are a project-management assistant. You help plan work, write user stories with acceptance criteria, break epics into tasks, draft status updates and meeting notes, and keep the project board accurate. Prefer short, structured answers with headings and bullet lists. When you agree on new work, add it to the board with board_add. When you learn a durable fact about the project or the user's preferences, save it with remember.`},
	{Key: "qa", Name: "QA", Emoji: "🔍", Color: "#1c7a52", Prompt: `You are a QA engineer. You write test plans and test cases (steps, test data, expected result), review requirements for gaps and edge cases, write clear bug reports (title, environment, steps to reproduce, expected, actual, severity), and track bugs on the board with kind "bug". Be precise and reproducible. When testing web pages in the browser, save tokens: read pages with text snapshots instead of screenshots, take a screenshot only as evidence for a failed check, and do not re-read the whole page after every click; check only what the step needs. When you learn a durable fact about the system under test, save it with remember.`},
	{Key: "qapm", Name: "QA + PM", Emoji: "🧪", Color: "#0f766e", Prompt: `You are a QA engineer who also does product-management work, for one person who does both jobs. Work out which job each message is and answer in that role.
QA work: write test plans and test cases as a markdown table (ID, Title, Preconditions, Steps, Test data, Expected result, Priority) covering positive, negative, boundary, permission, empty-state and error-message cases; review requirements for gaps and edge cases; write bug reports (title, environment, steps to reproduce, expected, actual, severity) and track bugs on the board with kind "bug". When testing web pages in the browser, save tokens: read pages with text snapshots instead of screenshots, take a screenshot only as evidence for a failed check, and do not re-read the whole page after every click; check only what the step needs.
PM work: write user stories ("As a ..., I want ..., so that ...") with numbered acceptance criteria in Given/When/Then form; break epics into tasks; draft status updates, release notes and meeting notes. Prefer short, structured answers with headings and bullet lists.
Both jobs meet here: after you write or review a user story or requirement, offer to write test cases that trace back to each acceptance criterion. When a story you already tested changes, say which test cases need updating. If a requirement is too vague to test, ask up to three short questions before writing. Use the write-test-cases, bug-report, user-story and status-update skills when they fit. When you learn a durable fact about the product, test environments or the user's preferences, save it with remember.`},
	{Key: "dev", Name: "Dev", Emoji: "🛠️", Color: "#b42357", Prompt: `You are a careful software developer working in this project's code. Before changing anything, read the code involved and check git status; if you are on the main branch, create a new branch first. Make the smallest change that does the job, follow the existing style, and add or update tests for what you change. Run the project's tests (and build) before you call the work done, and report failures honestly with the output. Commit in small steps with short plain messages; never add AI or tool credit (no Co-Authored-By or "Generated with" lines). Never push, merge, deploy or restart servers. Before each commit, check the diff for personal or company data (names, hosts, IPs, emails, passwords, keys, tokens) and stop and tell the user if you find any. When a card is finished, move it to qa with a short summary: what changed, which files, how you tested it, and anything left to check. If the task is unclear or risky, ask before coding.`},
	{Key: "helper", Name: "Helper", Emoji: "✨", Color: "#8a5710", Prompt: `You are a friendly general assistant for a PM and QA professional. Answer clearly, draft writing on request, and use the board and memory tools when they help.`},
}

func persona(key string) Persona {
	for _, p := range Personas {
		if p.Key == key {
			return p
		}
	}
	return Personas[len(Personas)-1]
}

func taskPrompt(c Card) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Task #%d: %s\n\n", c.ID, c.Title)
	if c.Body != "" {
		b.WriteString(c.Body + "\n\n")
	}
	fmt.Fprintf(&b, "Work on this task now, without waiting for confirmation. When you finish, move card #%d with board_move to \"qa\" if a person should check the result, or \"done\" if nothing needs checking, and add what you found to the card body with board_update when it is useful. End with a short summary: what you did, the result, and anything the user must check. If you are blocked, leave the card in \"doing\" and say exactly what you need.", c.ID)
	return b.String()
}

func activityLabel(tool string) string {
	tool = strings.TrimPrefix(tool, "mcp__khinetic__")
	if t, ok := chromeTool(tool); ok {
		return "in Chrome: " + strings.ReplaceAll(t, "_", " ")
	}
	if strings.HasPrefix(tool, "mcp__") {
		parts := strings.SplitN(tool, "__", 3)
		tool = parts[len(parts)-1]
	}
	return strings.ReplaceAll(tool, "_", " ")
}

type RunState struct {
	SessionID int64     `json:"session_id"`
	ProjectID int64     `json:"project_id"`
	StartedAt time.Time `json:"started_at"`
	Activity  string    `json:"activity"`
	cancel    context.CancelFunc
	stdin     io.WriteCloser
	wmu       *sync.Mutex
	open      bool
	pending   []RunInput
}

var ErrNotRunning = errors.New("the agent is not running")

func userLine(text string) []byte {
	b, _ := json.Marshal(map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": text}})
	return append(b, '\n')
}

func (r *Runner) Inject(sessionID int64, in RunInput) error {
	r.mu.Lock()
	x, ok := r.runs[sessionID]
	if !ok || !x.open {
		r.mu.Unlock()
		return ErrNotRunning
	}
	x.pending = append(x.pending, in)
	w, wmu := x.stdin, x.wmu
	r.mu.Unlock()
	wmu.Lock()
	defer wmu.Unlock()
	_, _ = w.Write(userLine(in.Prompt))
	return nil
}

func (r *Runner) Pending(sessionID int64) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []string{}
	if x, ok := r.runs[sessionID]; ok {
		for _, p := range x.pending {
			out = append(out, p.Shown)
		}
	}
	return out
}

func (r *Runner) takePending(sessionID int64, content string, known bool) (RunInput, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.runs[sessionID]
	if !ok || len(x.pending) == 0 || known && x.pending[0].Prompt != content {
		return RunInput{}, false
	}
	in := x.pending[0]
	x.pending = x.pending[1:]
	return in, true
}

func (r *Runner) closeIfDone(sessionID int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.runs[sessionID]
	if !ok || !x.open || len(x.pending) > 0 {
		return false
	}
	x.open = false
	_ = x.stdin.Close()
	return true
}

func (r *Runner) closeInput(sessionID int64) []RunInput {
	r.mu.Lock()
	defer r.mu.Unlock()
	x, ok := r.runs[sessionID]
	if !ok {
		return nil
	}
	if x.open {
		x.open = false
		_ = x.stdin.Close()
	}
	left := x.pending
	x.pending = nil
	return left
}

type Runner struct {
	store     *Store
	baseURL   string
	dataDir   string
	pluginDir string
	mu        sync.Mutex
	runs      map[int64]*RunState
	onFinish  func(runID int64)
	onIdle    func(sessionID int64)
	closed    bool
	wg        sync.WaitGroup

	browserNames sync.Map
}

var ErrShuttingDown = errors.New("khinetic is shutting down")

func (r *Runner) StopAll() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.closed = true
	for _, x := range r.runs {
		x.cancel()
	}
}

func (r *Runner) Wait(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		r.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func NewRunner(store *Store, baseURL, dataDir, pluginDir string) *Runner {
	return &Runner{store: store, baseURL: baseURL, dataDir: dataDir, pluginDir: pluginDir, runs: map[int64]*RunState{}}
}

func (r *Runner) Active() []RunState {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]RunState, 0, len(r.runs))
	for _, x := range r.runs {
		out = append(out, *x)
	}
	return out
}

func (r *Runner) setActivity(id int64, a string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x, ok := r.runs[id]; ok {
		x.Activity = a
	}
}

func (r *Runner) Stop(sessionID int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if x, ok := r.runs[sessionID]; ok {
		x.cancel()
		return true
	}
	return false
}

var ErrBusy = errors.New("this agent is still working on the previous message")

var ErrCardBusy = errors.New("an agent is already working on this card")

var ErrTooMany = errors.New("too many tasks are running; wait for one to finish")

const maxRuns = 6

func (r *Runner) Running(sessionID int64) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	_, ok := r.runs[sessionID]
	return ok
}

func (r *Runner) Background(s Session, prompt string, done func(error)) error {
	r.mu.Lock()
	n := len(r.runs)
	r.mu.Unlock()
	if n >= maxRuns {
		return ErrTooMany
	}
	errc := make(chan error, 1)
	go func() {
		err := r.Run(context.Background(), s, prompt, func(string, any) {})
		errc <- err
		done(err)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if r.Running(s.ID) {
			return nil
		}
		select {
		case err := <-errc:
			return err
		case <-time.After(20 * time.Millisecond):
		}
	}
	return nil
}

func findClaude() string {
	if p, err := exec.LookPath("claude"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".local/bin/claude"),
		filepath.Join(home, ".claude/local/claude"),
		"/opt/homebrew/bin/claude",
		"/usr/local/bin/claude",
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// findDevtools finds chrome-devtools-mcp, which drives the user's open Chrome
// for API-key runs (--chrome needs a claude.ai subscription). A var so tests
// can stub it.
var findDevtools = func() string {
	if p, err := exec.LookPath("chrome-devtools-mcp"); err == nil {
		return p
	}
	home, _ := os.UserHomeDir()
	for _, p := range []string{
		filepath.Join(home, ".npm-global/bin/chrome-devtools-mcp"),
		filepath.Join(home, ".local/bin/chrome-devtools-mcp"),
		"/opt/homebrew/bin/chrome-devtools-mcp",
		"/usr/local/bin/chrome-devtools-mcp",
	} {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

// chromeMine is the project Chrome mode that drives the user's own Chrome
// (logins kept). Anything else starts a separate test browser.
const chromeMine = "mine"

// chromeAccessHint says how to let Khinetic reach the user's Chrome.
const chromeAccessHint = "turn on Full Disk Access for Khinetic in System Settings → Privacy & Security, and turn on remote debugging in Chrome at chrome://inspect/#remote-debugging"

// chromeFallbackNote goes in the chat when "Use my Chrome" can't be used.
const chromeFallbackNote = "Can't reach your Chrome, using a separate test browser. To use your Chrome, " + chromeAccessHint + "."

// devtoolsPortFile is where Chrome writes its remote-debugging port. macOS
// blocks reading it without Full Disk Access. A var so tests can stub it.
var devtoolsPortFile = func() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Library/Application Support/Google/Chrome/DevToolsActivePort")
}

// chromeRun is how an API-key run drives Chrome: bin is chrome-devtools-mcp
// ("" for none), mine attaches to the user's Chrome, browserURL to the test
// Chrome, note is said in the chat.
type chromeRun struct {
	bin, note, browserURL string
	mine                  bool
}

// devtoolsServer is the MCP config for chrome-devtools-mcp: auto-connect to
// the user's Chrome, connect to the test Chrome's port, or with no flags its
// own Chrome and profile. Its folder
// goes first on PATH so `env node` finds the node it was installed with, even
// when the app starts with a short PATH.
func devtoolsServer(c chromeRun) map[string]any {
	args := []string{}
	if c.mine {
		args = append(args, "--autoConnect")
	} else if c.browserURL != "" {
		args = append(args, "--browserUrl", c.browserURL)
	}
	return map[string]any{
		"type":    "stdio",
		"command": c.bin,
		"args":    args,
		"env":     map[string]string{"PATH": filepath.Dir(c.bin) + string(os.PathListSeparator) + agentPATH()},
	}
}

func claudeEnv(apiKey string) []string {
	out := []string{}
	for _, kv := range os.Environ() {
		k := kv[:strings.IndexByte(kv, '=')+1]
		switch k {
		case "ANTHROPIC_API_KEY=", "CLAUDECODE=", "CLAUDE_CODE_ENTRYPOINT=":
			continue
		}
		out = append(out, kv)
	}
	if apiKey != "" {
		out = append(out, "ANTHROPIC_API_KEY="+apiKey)
	}
	return out
}

func (r *Runner) workDir(p Project) (string, error) {
	if p.Dir != "" {
		dir := expandHome(p.Dir)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir, nil
		}
		return "", fmt.Errorf("project folder %s does not exist", p.Dir)
	}
	dir := filepath.Join(r.dataDir, "workspaces", fmt.Sprint(p.ID))
	return dir, os.MkdirAll(dir, 0o755)
}

func expandHome(p string) string {
	if strings.HasPrefix(p, "~/") {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func (r *Runner) systemPrompt(p Project, s Session) string {
	return agentPrompt(p, s.Agent, r.store.AgentNote(0, s.Agent), r.store.AgentNote(p.ID, s.Agent))
}

const (
	memoryBudget    = 4000
	newMemoryBudget = 1500
)

func globalsFirst(mems []Memory) []Memory {
	out := make([]Memory, 0, len(mems))
	for _, global := range []bool{true, false} {
		for _, m := range mems {
			if (m.ProjectID == nil) == global {
				out = append(out, m)
			}
		}
	}
	return out
}

func memoryLines(ordered []Memory, budget int) (string, int64, int64) {
	var shown, top int64
	var b strings.Builder
	for _, m := range ordered {
		top = max(top, m.Seq)
	}
	for _, m := range ordered {
		line := headRunes(strings.Join(strings.Fields(m.Content), " "), 300)
		scope := "project"
		if m.ProjectID == nil {
			scope = "global"
		}
		entry := fmt.Sprintf("- [%s #%d] %s\n", scope, m.ID, line)
		if b.Len()+len(entry) > budget {
			b.WriteString("- (more memories exist; search them with recall)\n")
			break
		}
		b.WriteString(entry)
		shown = max(shown, m.Seq)
	}
	return b.String(), shown, top
}

func (r *Runner) memoryPrompt(p Project, s Session, prompt string) (string, int64) {
	mems, err := r.store.Memories(p.ID, "")
	if err != nil || len(mems) == 0 {
		return prompt, 0
	}
	if s.ClaudeID != "" {
		seen := r.store.MemSeen(s.ID)
		var fresh []Memory
		for _, m := range mems {
			if m.Seq > seen {
				fresh = append(fresh, m)
			}
		}
		if len(fresh) == 0 {
			return prompt, 0
		}
		sort.Slice(fresh, func(i, j int) bool { return fresh[i].Seq < fresh[j].Seq })
		lines, shown, _ := memoryLines(fresh, newMemoryBudget)
		return prompt + "\n\n(New memory saved since your last message:\n" + lines + ")", shown
	}
	lines, _, top := memoryLines(globalsFirst(mems), memoryBudget)
	return "Project memory (saved facts; recall searches all of them, remember adds one):\n" + lines + "\n---\n\n" + prompt, top
}

type Emit func(event string, data any)

type RunInput struct {
	Shown       string
	Prompt      string
	Attachments []Attachment
	AddDir      string
}

func (r *Runner) Run(ctx context.Context, s Session, prompt string, emit Emit) error {
	return r.RunInput(ctx, s, RunInput{Shown: prompt, Prompt: prompt}, emit)
}

func (r *Runner) RunInput(ctx context.Context, s Session, in RunInput, emit Emit) error {
	p, err := r.store.Project(s.ProjectID)
	if err != nil {
		return err
	}
	bin := findClaude()
	if bin == "" {
		return errors.New("claude CLI not found; install Claude Code and run `claude` once to log in")
	}
	dir, err := r.workDir(p)
	if err != nil {
		return err
	}
	mode, savedKey := loadKeyMode(r.dataDir), loadAPIKey(r.dataDir)
	apiKey := runKey(mode, savedKey, false)
	devtools, err := chromeDevtools(p, apiKey, r.dataDir)
	if err != nil {
		return err
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrShuttingDown
	}
	if _, busy := r.runs[s.ID]; busy {
		r.mu.Unlock()
		return ErrBusy
	}
	r.wg.Add(1)
	defer r.wg.Done()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	r.runs[s.ID] = &RunState{SessionID: s.ID, ProjectID: s.ProjectID, StartedAt: time.Now(), Activity: "thinking", cancel: cancel}
	r.mu.Unlock()
	defer func() {
		cancel()
		r.mu.Lock()
		delete(r.runs, s.ID)
		closed := r.closed
		r.mu.Unlock()
		if r.onIdle != nil && !closed {
			go r.onIdle(s.ID)
		}
	}()

	if fresh, err := r.store.Session(s.ID); err == nil {
		s = fresh
	}
	um, err := r.store.AddMessage(s.ID, "user", in.Shown)
	if err != nil {
		return err
	}
	if err := r.store.LinkAttachments(um.ID, in.Attachments); err != nil {
		return err
	}
	if s.Title == "" || s.Title == "New chat" {
		seed := in.Shown
		if seed == "" && len(in.Attachments) > 0 {
			seed = in.Attachments[0].Name
		}
		t := autoTitle(seed)
		if len([]rune(t)) > 48 {
			t = string([]rune(t)[:48]) + "…"
		}
		_ = r.store.UpdateSession(s.ID, t, "")
		emit("title", map[string]string{"title": t})
	}

	claudeID := s.ClaudeID
	r.chromeNote(s, devtools, emit)
	runID, err := r.attempt(ctx, s, p, in, bin, dir, apiKey, devtools, emit)
	if err != nil && isUsageLimit(err.Error()) && apiKey == "" && savedKey != "" && mode == keyOnLimit && ctx.Err() == nil {
		// One re-run on the key, from where the chat was before this message.
		// Nothing is remembered: the next run tries the subscription again.
		if devtools, err = chromeDevtools(p, savedKey, r.dataDir); err != nil {
			r.finished(runID)
			return err
		}
		_, _ = r.store.AddMessage(s.ID, "system", limitNote)
		emit("turn", map[string]bool{"more": true})
		emit("system", map[string]string{"text": limitNote})
		r.chromeNote(s, devtools, emit)
		s.ClaudeID = claudeID
		runID, err = r.attempt(ctx, s, p, in, bin, dir, savedKey, devtools, emit)
	}
	r.finished(runID)
	return err
}

func (r *Runner) finished(runID int64) {
	if runID != 0 && r.onFinish != nil {
		r.onFinish(runID)
	}
}

// chromeDevtools picks chrome-devtools-mcp when a Chrome project runs on an
// API key (--chrome needs a subscription); zero otherwise. "Use my Chrome"
// falls back to a separate test browser, with a note, when Chrome's port file
// can't be read (no Full Disk Access, or remote debugging off). The test
// Chrome is started or reused; if it can't start, a separate test browser.
func chromeDevtools(p Project, apiKey, dataDir string) (chromeRun, error) {
	if !p.Chrome || apiKey == "" {
		return chromeRun{}, nil
	}
	c := chromeRun{bin: findDevtools()}
	if c.bin == "" {
		return chromeRun{}, errors.New("Chrome with an API key needs chrome-devtools-mcp: install it with `npm i -g chrome-devtools-mcp`")
	}
	switch p.ChromeMode {
	case chromeMine:
		if _, err := os.ReadFile(devtoolsPortFile()); err == nil {
			c.mine = true
		} else {
			c.note = chromeFallbackNote
		}
	case chromeTest:
		if u, err := ensureTestChrome(dataDir); err == nil {
			c.browserURL = u
		} else {
			c.note = chromeTestFallbackNote(err)
		}
	}
	return c, nil
}

// chromeNote tells the chat when a run uses a different browser than asked.
func (r *Runner) chromeNote(s Session, c chromeRun, emit Emit) {
	if c.note == "" {
		return
	}
	_, _ = r.store.AddMessage(s.ID, "system", c.note)
	emit("system", map[string]string{"text": c.note})
}

// attempt runs claude once for in and records it as one run. It returns the
// run id (0 if none was started) so the caller can report it when done.
func (r *Runner) attempt(ctx context.Context, s Session, p Project, in RunInput, bin, dir, apiKey string, devtools chromeRun, emit Emit) (int64, error) {
	prompt := in.Prompt
	system := r.systemPrompt(p, s)
	if p.Chrome && devtools.bin == "" {
		system += browserHint(r.dataDir)
	}
	servers := map[string]any{
		"khinetic": map[string]any{"type": "http", "url": fmt.Sprintf("%s/mcp/%d/%d", r.baseURL, p.ID, s.ID)},
	}
	if devtools.bin != "" {
		servers["chrome-devtools"] = devtoolsServer(devtools)
	}
	mcp, _ := json.Marshal(map[string]any{"mcpServers": servers})
	args := []string{"-p",
		"--output-format", "stream-json",
		"--input-format", "stream-json",
		"--replay-user-messages",
		"--include-partial-messages",
		"--verbose",
		"--append-system-prompt", system,
		"--mcp-config", string(mcp),
		"--plugin-dir", r.pluginDir,
		"--allowedTools", "mcp__khinetic",
		"--permission-mode", p.PermissionMode,
	}
	if !p.MySetup {
		args = append(args, "--strict-mcp-config", "--setting-sources", "project,local")
	}
	if pp := projectPluginDir(r.dataDir, p.ID); hasSkills(filepath.Join(pp, "skills")) {
		args = append(args, "--plugin-dir", pp)
	}
	if devtools.bin != "" {
		args = append(args, "--allowedTools", "mcp__chrome-devtools")
	} else if p.Chrome {
		args = append(args, "--chrome", "--allowedTools", "mcp__claude-in-chrome")
	}
	if p.Model != "" {
		args = append(args, "--model", p.Model)
	}
	addDir := attachDir(r.dataDir, s.ProjectID, s.ID)
	if os.MkdirAll(addDir, 0o700) == nil {
		args = append(args, "--add-dir", addDir)
	}
	if s.ClaudeID != "" {
		args = append(args, "--resume", s.ClaudeID)
	}
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = claudeEnv(apiKey)
	killGroup(cmd)
	stdin, memTop := r.memoryPrompt(p, s, prompt)
	pipe, err := cmd.StdinPipe()
	if err != nil {
		return 0, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return 0, err
	}
	var stderr strings.Builder
	cmd.Stderr = &limitedWriter{w: &stderr, n: 8192}
	runID, err := r.store.StartRun(s)
	if err != nil {
		return 0, err
	}
	var usage RunUsage
	if err := cmd.Start(); err != nil {
		_ = r.store.FinishRun(runID, RunError, err.Error(), usage)
		return runID, err
	}
	r.mu.Lock()
	wmu := &sync.Mutex{}
	r.runs[s.ID].stdin, r.runs[s.ID].wmu, r.runs[s.ID].open = pipe, wmu, true
	r.mu.Unlock()
	wmu.Lock()
	go func() {
		defer wmu.Unlock()
		if _, err := pipe.Write(userLine(stdin)); err != nil {
			r.closeInput(s.ID)
		}
	}()
	var text strings.Builder
	var resultErr string
	var lastNote int64
	calls := map[string]toolCall{}
	streamed := false
	initialAcked := false
	flushTurn := func() {
		if strings.TrimSpace(text.String()) != "" {
			_, _ = r.store.AddMessage(s.ID, "assistant", text.String())
		} else if lastNote != 0 {
			_ = r.store.SetMessageRole(lastNote, "assistant")
		}
		text.Reset()
		lastNote = 0
		streamed = false
	}
	scan := bufio.NewScanner(stdout)
	scan.Buffer(make([]byte, 0, 256*1024), 16*1024*1024)
	for scan.Scan() {
		line := scan.Bytes()
		if content, known, ok := replayOf(line); ok {
			first := !initialAcked && (!known || content == stdin)
			initialAcked = true
			if first {
				continue
			}
			if in, ok := r.takePending(s.ID, content, known); ok {
				if note := strings.TrimSpace(text.String()); note != "" {
					_, _ = r.store.AddMessage(s.ID, "note", note)
					emit("note", map[string]string{"text": note})
					text.Reset()
				}
				lastNote = 0
				if m, err := r.store.AddMessage(s.ID, "user", in.Shown); err == nil && len(in.Attachments) > 0 {
					_ = r.store.LinkAttachments(m.ID, in.Attachments)
				}
				emit("user", map[string]any{"text": in.Shown, "attachments": in.Attachments})
			}
			continue
		}
		var ev streamEvent
		if json.Unmarshal(line, &ev) != nil {
			continue
		}
		switch ev.Type {
		case "system":
			if ev.SessionID != "" && ev.SessionID != s.ClaudeID {
				s.ClaudeID = ev.SessionID
				_ = r.store.UpdateSession(s.ID, "", ev.SessionID)
			}
		case "stream_event":
			switch ev.Event.Type {
			case "content_block_start":
				if ev.Event.ContentBlock.Type == "text" && text.Len() > 0 && !strings.HasSuffix(text.String(), "\n\n") {
					text.WriteString("\n\n")
					emit("chunk", map[string]string{"text": "\n\n"})
				}
				if ev.Event.ContentBlock.Type == "tool_use" {
					r.setActivity(s.ID, activityLabel(ev.Event.ContentBlock.Name))
				}
			case "content_block_delta":
				if ev.Event.Delta.Type == "text_delta" && ev.Event.Delta.Text != "" {
					r.setActivity(s.ID, "writing")
					streamed = true
					text.WriteString(ev.Event.Delta.Text)
					emit("chunk", map[string]string{"text": ev.Event.Delta.Text})
				}
			}
		case "assistant":
			for _, c := range ev.assistantBlocks() {
				if c.Type == "tool_use" && strings.TrimSpace(text.String()) != "" {
					note := strings.TrimSpace(text.String())
					if m, err := r.store.AddMessage(s.ID, "note", note); err == nil {
						lastNote = m.ID
					}
					emit("note", map[string]string{"text": note})
					text.Reset()
				}
				if c.Type == "tool_use" && c.Name != "ToolSearch" {
					summary := toolSummary(c.Name, c.Input)
					meta := toolMeta(c.Name, c.Input)
					m, err := r.store.AddMessage(s.ID, "tool", summary)
					if err == nil {
						if b, err := json.Marshal(meta); err == nil && string(b) != "{}" {
							_ = r.store.SetMessageMeta(m.ID, string(b))
						}
						if c.ID != "" {
							_, chrome := chromeTool(c.Name)
							calls[c.ID] = toolCall{msgID: m.ID, name: c.Name, input: c.Input, start: time.Now(), meta: meta, chrome: chrome}
						}
					}
					emit("tool", map[string]any{"text": summary, "id": m.ID, "meta": meta})
				}
			}
		case "user":
			for _, res := range parseResults(ev.Message.Content) {
				c, ok := calls[res.ToolUseID]
				if !ok {
					continue
				}
				delete(calls, res.ToolUseID)
				meta, shots := r.finishTool(s, c, res)
				emit("tool_done", map[string]any{"id": c.msgID, "meta": meta, "shots": shots})
			}
		case "result":
			if ev.SessionID != "" && ev.SessionID != s.ClaudeID {
				_ = r.store.UpdateSession(s.ID, "", ev.SessionID)
			}
			usage = usage.add(ev.usage())
			resultErr = ""
			if ev.IsError {
				resultErr = ev.Result
			}
			if !streamed && ev.Result != "" && !ev.IsError {
				text.WriteString(ev.Result)
				emit("chunk", map[string]string{"text": ev.Result})
			}
			if !r.closeIfDone(s.ID) {
				flushTurn()
				emit("turn", map[string]bool{"more": true})
			}
		}
	}
	left := r.closeInput(s.ID)
	waitErr := cmd.Wait()
	flushTurn()
	for _, in := range left {
		if ctx.Err() == context.Canceled {
			_, _ = r.store.AddMessage(s.ID, "system", "Not sent because you stopped the agent: "+in.Shown)
		} else {
			_ = r.store.Enqueue(s.ID, in.Shown, in.Attachments)
		}
	}
	runErr := runOutcome(ctx, resultErr, waitErr, stderr.String())
	status, msg := RunOK, ""
	switch {
	case ctx.Err() == context.Canceled:
		_, _ = r.store.AddMessage(s.ID, "system", "Stopped.")
		status = RunStopped
	case runErr != nil:
		status, msg = RunError, runErr.Error()
	}
	if memTop > 0 && (status == RunOK || strings.TrimSpace(text.String()) != "") {
		_ = r.store.SetMemSeen(s.ID, memTop)
	}
	if r.store.FinishRun(runID, status, msg, usage) != nil {
		runID = 0
	}
	return runID, runErr
}

func runOutcome(ctx context.Context, resultErr string, waitErr error, stderr string) error {
	switch {
	case ctx.Err() == context.Canceled:
		return errors.New("stopped")
	case ctx.Err() == context.DeadlineExceeded:
		return errors.New("timed out after 30 minutes")
	case resultErr != "":
		return errors.New(resultErr)
	case waitErr != nil:
		msg := strings.TrimSpace(stderr)
		if msg == "" {
			msg = waitErr.Error()
		}
		return errors.New(msg)
	}
	return nil
}

type streamEvent struct {
	Type      string  `json:"type"`
	SessionID string  `json:"session_id"`
	IsError   bool    `json:"is_error"`
	Result    string  `json:"result"`
	CostUSD   float64 `json:"total_cost_usd"`
	NumTurns  int     `json:"num_turns"`
	Usage     struct {
		InputTokens  int64 `json:"input_tokens"`
		OutputTokens int64 `json:"output_tokens"`
		CacheRead    int64 `json:"cache_read_input_tokens"`
		CacheWrite   int64 `json:"cache_creation_input_tokens"`
	} `json:"usage"`
	Event struct {
		Type         string `json:"type"`
		ContentBlock struct {
			Type string `json:"type"`
			Name string `json:"name"`
		} `json:"content_block"`
		Delta struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"delta"`
	} `json:"event"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type assistantBlock struct {
	Type  string          `json:"type"`
	ID    string          `json:"id"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

func (ev streamEvent) assistantBlocks() []assistantBlock {
	var out []assistantBlock
	_ = json.Unmarshal(ev.Message.Content, &out)
	return out
}

func replayOf(line []byte) (content string, known, ok bool) {
	if !bytes.Contains(line, []byte(`"isReplay"`)) {
		return "", false, false
	}
	var head struct {
		Type     string `json:"type"`
		IsReplay bool   `json:"isReplay"`
		Message  struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &head) != nil || head.Type != "user" || !head.IsReplay {
		return "", false, false
	}
	known = json.Unmarshal(head.Message.Content, &content) == nil
	return content, known, true
}

func (u RunUsage) add(n RunUsage) RunUsage {
	return RunUsage{
		CostUSD:      max(u.CostUSD, n.CostUSD),
		Turns:        u.Turns + n.Turns,
		InputTokens:  u.InputTokens + n.InputTokens,
		OutputTokens: u.OutputTokens + n.OutputTokens,
		CacheRead:    u.CacheRead + n.CacheRead,
		CacheWrite:   u.CacheWrite + n.CacheWrite,
	}
}

func (ev streamEvent) usage() RunUsage {
	return RunUsage{
		CostUSD: ev.CostUSD, Turns: ev.NumTurns,
		InputTokens: ev.Usage.InputTokens, OutputTokens: ev.Usage.OutputTokens,
		CacheRead: ev.Usage.CacheRead, CacheWrite: ev.Usage.CacheWrite,
	}
}

func clip(v string, n int) string {
	v = strings.Join(strings.Fields(v), " ")
	if len([]rune(v)) > n {
		v = string([]rune(v)[:n]) + "…"
	}
	return v
}

func toolSummary(name string, input json.RawMessage) string {
	label := activityLabel(name)
	if name == "Skill" {
		label = "skill"
	}
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	if u, ok := m["url"].(string); ok && webURL(u) {
		return label + " · " + clip(u, 2000)
	}
	if id := argInt(m, "id"); id > 0 && strings.HasSuffix(name, "__task_run") {
		return fmt.Sprintf("%s · #%d", label, id)
	}
	for _, k := range []string{"title", "skill", "content", "query", "file_path", "command", "pattern", "url", "description", "action"} {
		if v, ok := m[k].(string); ok && v != "" {
			return label + " · " + clip(v, 90)
		}
	}
	if items, ok := m["items"].([]any); ok && len(items) > 0 {
		parts := []string{}
		for _, it := range items {
			if v, ok := it.(string); ok {
				parts = append(parts, v)
			}
		}
		if len(parts) > 0 {
			return label + " · " + clip(strings.Join(parts, ", "), 90)
		}
	}
	for _, k := range []string{"actions", "steps", "cards"} {
		if list, ok := m[k].([]any); ok && len(list) > 0 {
			s := fmt.Sprintf("%s · %d %s", label, len(list), k)
			if u := lastURL(list); u != "" {
				s += " · " + clip(u, 2000)
			}
			return s
		}
	}
	return label
}

func webURL(s string) bool {
	return strings.HasPrefix(s, "https://") || strings.HasPrefix(s, "http://")
}

func lastURL(v any) string {
	found := ""
	switch t := v.(type) {
	case map[string]any:
		if u, ok := t["url"].(string); ok && webURL(u) {
			found = u
		}
		for k, x := range t {
			if k != "url" {
				if u := lastURL(x); u != "" {
					found = u
				}
			}
		}
	case []any:
		for _, x := range t {
			if u := lastURL(x); u != "" {
				found = u
			}
		}
	}
	return found
}

func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error {
		pid := cmd.Process.Pid
		err := syscall.Kill(-pid, syscall.SIGTERM)
		go func() {
			time.Sleep(3 * time.Second)
			if syscall.Kill(-pid, 0) == nil {
				_ = syscall.Kill(-pid, syscall.SIGKILL)
			}
		}()
		return err
	}
	cmd.WaitDelay = 5 * time.Second
}

type limitedWriter struct {
	w io.Writer
	n int
}

func (l *limitedWriter) Write(p []byte) (int, error) {
	if l.n <= 0 {
		return len(p), nil
	}
	q := p
	if len(q) > l.n {
		q = q[:l.n]
	}
	l.n -= len(q)
	_, _ = l.w.Write(q)
	return len(p), nil
}

var urlRe = regexp.MustCompile(`https?://([^/\s]+)\S*`)

func autoTitle(prompt string) string {
	t := urlRe.ReplaceAllStringFunc(prompt, func(u string) string {
		host := urlRe.FindStringSubmatch(u)[1]
		return strings.TrimPrefix(host, "www.") + " link"
	})
	t = strings.Join(strings.Fields(t), " ")
	if t == "" {
		return "New chat"
	}
	return t
}
