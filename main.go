package main

import (
	"context"
	"embed"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
)

//go:embed web
var webFS embed.FS

type App struct {
	store   *Store
	runner  *Runner
	skills  Skills
	events  *Hub
	updates updater
	auto    sync.Mutex
	desktop func(title, body string)
	backups *Backups
	restart chan struct{}
}

var version = "dev"

type config struct {
	addr    string
	dataDir string
	host    string
	open    bool
	parent  int
}

const (
	defaultAddr = "127.0.0.1:7790"
	defaultHost = "khinetic.localhost"
)

func defaultDataDir() string {
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".khinetic")
}

func serverFlags(fs *flag.FlagSet, cfg *config) {
	fs.StringVar(&cfg.addr, "addr", defaultAddr, "listen address")
	fs.StringVar(&cfg.dataDir, "data", defaultDataDir(), "data folder (database, workspaces)")
	fs.StringVar(&cfg.host, "host", defaultHost, "name to open in the browser: localhost or a name ending in .localhost")
}

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "install", "uninstall", "update", "version":
			if err := command(os.Args[1], os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, "khinetic:", err)
				os.Exit(1)
			}
			return
		}
	}
	var cfg config
	serverFlags(flag.CommandLine, &cfg)
	flag.Usage = usage
	flag.BoolVar(&cfg.open, "open", false, "open the browser after starting")
	flag.IntVar(&cfg.parent, "parent", 0, "stop when the process with this id exits (used by the desktop app)")
	flag.Parse()
	if !localName(cfg.host) {
		log.Fatalf("-host %q must be localhost or end in .localhost", cfg.host)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if cfg.parent > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithCancel(ctx)
		defer cancel()
		go watchParent(ctx, cfg.parent, time.Second, cancel)
	}
	if err := run(ctx, cfg); err != nil {
		if errors.Is(err, errRestart) {
			stop()
			err = reexec()
		}
		log.Print(err)
		if errors.Is(err, errAlreadyRunning) {
			os.Exit(exitAlreadyRunning)
		}
		os.Exit(1)
	}
}

const versionFile = "last-version"

func startBackupKind(dataDir string) string {
	last, err := os.ReadFile(filepath.Join(dataDir, versionFile))
	if err == nil && strings.TrimSpace(string(last)) == version {
		return "auto"
	}
	return "upgrade"
}

func newApp(cfg config) (*App, error) {
	if err := os.MkdirAll(cfg.dataDir, 0o700); err != nil {
		return nil, err
	}
	_ = os.Chmod(cfg.dataDir, 0o700)
	dbPath := filepath.Join(cfg.dataDir, "khinetic.db")
	backups := newBackups(cfg.dataDir, dbPath)
	if err := backups.applyPendingRestore(); err != nil {
		log.Print(err)
	}
	_, statErr := os.Stat(dbPath)
	firstRun := errors.Is(statErr, os.ErrNotExist)
	if !firstRun {
		if _, err := backups.snapshot(startBackupKind(cfg.dataDir), time.Now()); err != nil {
			log.Printf("backup before start: %v", err)
		}
	}

	store, err := OpenStore(dbPath)
	if err != nil {
		return nil, err
	}
	backups.db = store.db
	if err := os.WriteFile(filepath.Join(cfg.dataDir, versionFile), []byte(version), 0o600); err != nil {
		log.Printf("version file: %v", err)
	}
	for _, f := range []string{dbPath, dbPath + "-wal", dbPath + "-shm"} {
		_ = os.Chmod(f, 0o600)
	}
	pluginDir := filepath.Join(cfg.dataDir, "plugin")
	skills := Skills{dir: filepath.Join(pluginDir, "skills"), trash: filepath.Join(cfg.dataDir, "trash", "skills")}
	if err := skills.Init(pluginDir); err != nil {
		store.db.Close()
		return nil, err
	}
	app := &App{
		store:   store,
		runner:  NewRunner(store, "http://"+cfg.addr, cfg.dataDir, pluginDir),
		skills:  skills,
		events:  NewHub(),
		backups: backups,
		restart: make(chan struct{}, 1),
	}
	if runtime.GOOS == "darwin" {
		app.desktop = desktopNotify
	}
	app.runner.onFinish = app.runFinished
	app.runner.onIdle = app.runIdle
	store.onDone = app.cardDone
	store.onReady = app.startIfReady
	if firstRun {
		if _, err := store.SaveProject(Project{Name: "My first project"}); err != nil {
			store.db.Close()
			return nil, err
		}
	}
	return app, nil
}

func run(ctx context.Context, cfg config) error {
	lock, err := lockData(cfg.dataDir)
	if err != nil {
		return err
	}
	defer lock.release()
	trimLog(filepath.Join(cfg.dataDir, "khinetic.log"), maxLogSize)
	app, err := newApp(cfg)
	if err != nil {
		return err
	}
	url := browserURL(cfg)
	log.Printf("khinetic %s on %s  (data %s)", version, url, cfg.dataDir)
	app.loadUpdateFailure(cfg.dataDir)
	go app.checkUpdates(ctx)
	go app.remindLoop(ctx)
	go app.scheduleLoop(ctx)
	go app.statusLoop(ctx)
	go app.backups.loop(ctx.Done())
	if findClaude() == "" {
		log.Printf("warning: claude CLI not found, chat will not work until Claude Code is installed")
	}
	if cfg.open {
		go func() {
			time.Sleep(400 * time.Millisecond)
			_ = exec.Command("open", url).Start()
		}()
	}
	srv := &http.Server{Addr: cfg.addr, Handler: app.routes(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	go func() {
		if waitUp("http://"+cfg.addr+"/api/meta", 10*time.Second) == nil {
			if err := lock.publish(url); err != nil {
				log.Printf("url file: %v", err)
			}
			app.drainAllQueues()
			app.startPending()
		}
	}()
	select {
	case err := <-errc:
		app.runner.StopAll()
		app.store.db.Close()
		return err
	case <-ctx.Done():
	case <-app.restart:
		log.Printf("restarting")
		if err := app.shutdown(srv, 10*time.Second); err != nil {
			log.Printf("shutdown: %v", err)
		}
		return errRestart
	}
	log.Printf("shutting down")
	if err := app.shutdown(srv, 10*time.Second); err != nil {
		log.Printf("shutdown: %v", err)
	}
	return nil
}

var errRestart = errors.New("restart")

func reexec() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return syscall.Exec(exe, restartArgs(os.Args), os.Environ())
}

func restartArgs(args []string) []string {
	out := []string{args[0]}
	for _, a := range args[1:] {
		switch a {
		case "-open", "--open", "-open=true", "--open=true":
			continue
		}
		out = append(out, a)
	}
	return out
}

func (a *App) requestRestart() bool {
	if a.restart == nil {
		return false
	}
	select {
	case a.restart <- struct{}{}:
	default:
	}
	return true
}

func (a *App) shutdown(srv *http.Server, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	a.runner.StopAll()
	a.events.Close()
	err := srv.Shutdown(ctx)
	werr := a.runner.Wait(ctx)
	if werr != nil {
		if err == nil {
			err = werr
		}
		return err
	}
	if cerr := a.store.db.Close(); err == nil {
		err = cerr
	}
	return err
}

const csp = "default-src 'self'; img-src 'self' data: blob:; style-src 'self' 'unsafe-inline'; script-src 'self'; connect-src 'self'; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'"

func (a *App) routes() http.Handler {
	mux := http.NewServeMux()
	static, _ := fs.Sub(webFS, "web")
	files := http.FileServer(http.FS(static))
	mux.Handle("GET /", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("X-Content-Type-Options", "nosniff")
		files.ServeHTTP(w, r)
	}))
	mux.HandleFunc("POST /mcp/{project}", a.handleMCP)
	mux.HandleFunc("GET /mcp/{project}", a.handleMCP)
	mux.HandleFunc("POST /mcp/{project}/{session}", a.handleMCP)
	mux.HandleFunc("GET /mcp/{project}/{session}", a.handleMCP)
	a.apiRoutes(mux)
	return localOnly(limitBody(mux))
}

func localOnly(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !localName(hostOnly(r.Host)) {
			http.Error(w, "unknown host; open Khinetic at http://"+defaultHost, http.StatusMisdirectedRequest)
			return
		}
		if o := r.Header.Get("Origin"); o != "" && o != "http://"+r.Host {
			http.Error(w, "cross-origin request refused", http.StatusForbidden)
			return
		}
		if site := r.Header.Get("Sec-Fetch-Site"); r.Method != http.MethodGet && r.Method != http.MethodHead && site != "" && site != "same-origin" && site != "none" {
			http.Error(w, "cross-site request refused", http.StatusForbidden)
			return
		}
		h.ServeHTTP(w, r)
	})
}

type HubMsg struct {
	Event string
	Data  string
}

type Hub struct {
	mu     sync.Mutex
	subs   map[chan HubMsg]struct{}
	closed bool
}

func NewHub() *Hub { return &Hub{subs: map[chan HubMsg]struct{}{}} }

func (h *Hub) Subscribe() chan HubMsg {
	ch := make(chan HubMsg, 16)
	h.mu.Lock()
	if h.closed {
		close(ch)
	} else {
		h.subs[ch] = struct{}{}
	}
	h.mu.Unlock()
	return ch
}

func (h *Hub) Unsubscribe(ch chan HubMsg) {
	h.mu.Lock()
	if _, ok := h.subs[ch]; ok {
		delete(h.subs, ch)
		close(ch)
	}
	h.mu.Unlock()
}

func (h *Hub) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.subs)
}

func (h *Hub) Close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for ch := range h.subs {
		delete(h.subs, ch)
		close(ch)
	}
}

func (h *Hub) Publish(projectID int64) {
	h.Send("changed", fmt.Sprintf(`{"project":%d}`, projectID))
}

func (h *Hub) Send(event, data string) {
	msg := HubMsg{Event: event, Data: data}
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.subs {
		select {
		case ch <- msg:
		default:
		}
	}
}

func usage() {
	out := flag.CommandLine.Output()
	fmt.Fprint(out, `Usage: khinetic [command] [flags]

Commands:
  install     start Khinetic now and at every login, and add Khinetic.app
  update      download the latest release and restart (-force while agents work)
  uninstall   stop Khinetic and remove it from login; your data stays
  version     print the version

With no command, Khinetic runs in this terminal with these flags:
`)
	flag.PrintDefaults()
}

const maxLogSize = 8 << 20

func trimLog(path string, limit int64) {
	if st, err := os.Stat(path); err == nil && st.Size() > limit {
		_ = os.Truncate(path, 0)
	}
}
