package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	db      *sql.DB
	onDone  func(int64)
	onReady func(int64)
	depsMu  sync.Mutex
}

type Project struct {
	ID             int64  `json:"id"`
	Name           string `json:"name"`
	Dir            string `json:"dir"`
	Emoji          string `json:"emoji"`
	PermissionMode string `json:"permission_mode"`
	Model          string `json:"model"`
	Chrome         bool   `json:"chrome"`
	ChromeMode     string `json:"chrome_mode"` // API-key runs: "" separate test browser, "mine" the user's Chrome
	MySetup        bool   `json:"my_setup"`
	DefaultAgent   string `json:"default_agent"`
	CreatedAt      string `json:"created_at"`
}

type Session struct {
	ID         int64  `json:"id"`
	ProjectID  int64  `json:"project_id"`
	Title      string `json:"title"`
	Agent      string `json:"agent"`
	ClaudeID   string `json:"claude_id"`
	CardID     *int64 `json:"card_id"`
	Pinned     bool   `json:"pinned"`
	Icon       string `json:"icon"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
	ParentID   *int64 `json:"parent_id"`
	LastStatus string `json:"last_status"`
	Running    bool   `json:"running"`
}

const sessionCols = `id,project_id,title,agent,claude_id,card_id,pinned,icon,created_at,updated_at,parent_id,
	COALESCE((SELECT r.status FROM runs r WHERE r.session_id=sessions.id AND r.side=0 ORDER BY r.id DESC LIMIT 1),'')`

func (x *Session) fields() []any {
	return []any{&x.ID, &x.ProjectID, &x.Title, &x.Agent, &x.ClaudeID, &x.CardID, &x.Pinned, &x.Icon, &x.CreatedAt, &x.UpdatedAt, &x.ParentID, &x.LastStatus}
}

type Message struct {
	ID          int64           `json:"id"`
	SessionID   int64           `json:"session_id"`
	Role        string          `json:"role"`
	Content     string          `json:"content"`
	CreatedAt   string          `json:"created_at"`
	Meta        json.RawMessage `json:"meta,omitempty"`
	Attachments []Attachment    `json:"attachments,omitempty"`
}

type Card struct {
	ID        int64   `json:"id"`
	ProjectID int64   `json:"project_id"`
	Title     string  `json:"title"`
	Body      string  `json:"body"`
	Column    string  `json:"column"`
	Kind      string  `json:"kind"`
	Priority  string  `json:"priority"`
	Position  int     `json:"position"`
	CreatedAt string  `json:"created_at"`
	UpdatedAt string  `json:"updated_at"`
	RunAgent  string  `json:"run_agent"`
	WaitsFor  []int64 `json:"waits_for"`
	Blocked   bool    `json:"blocked"`
	SessionID *int64  `json:"session_id,omitempty"`
	Agent     string  `json:"agent,omitempty"`
	Running   bool    `json:"running,omitempty"`
	Origin    string  `json:"origin,omitempty"`
	FromChat  *int64  `json:"from_chat,omitempty"`
	By        string  `json:"-"`
}

type Memory struct {
	ID        int64  `json:"id"`
	ProjectID *int64 `json:"project_id"`
	Content   string `json:"content"`
	Tags      string `json:"tags"`
	CreatedAt string `json:"created_at"`
	Seq       int64  `json:"-"`
}

type Artifact struct {
	ID           int64  `json:"id"`
	ProjectID    int64  `json:"project_id"`
	Title        string `json:"title"`
	Kind         string `json:"kind"`
	Content      string `json:"content,omitempty"`
	Size         int    `json:"size"`
	CreatedAt    string `json:"created_at"`
	UpdatedAt    string `json:"updated_at"`
	SessionID    *int64 `json:"session_id,omitempty"`
	SessionTitle string `json:"session_title,omitempty"`
}

var ArtifactKinds = []string{"html", "markdown", "svg"}

const maxArtifact = 900 << 10

var (
	Columns    = []string{"todo", "doing", "qa", "done"}
	Kinds      = []string{"task", "story", "bug"}
	Priorities = []string{"low", "normal", "high", "urgent"}
)

var ErrInvalid = errors.New("invalid input")

type invalidError struct{ msg string }

func (e invalidError) Error() string        { return e.msg }
func (e invalidError) Is(target error) bool { return target == ErrInvalid }

func invalid(format string, args ...any) error {
	return invalidError{fmt.Sprintf(format, args...)}
}

const schema = `
CREATE TABLE IF NOT EXISTS projects (
  id INTEGER PRIMARY KEY,
  name TEXT NOT NULL,
  dir TEXT NOT NULL DEFAULT '',
  emoji TEXT NOT NULL DEFAULT '📁',
  permission_mode TEXT NOT NULL DEFAULT 'acceptEdits',
  model TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS sessions (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  agent TEXT NOT NULL DEFAULT '',
  claude_id TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS messages (
  id INTEGER PRIMARY KEY,
  session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  role TEXT NOT NULL,
  content TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS cards (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  body TEXT NOT NULL DEFAULT '',
  col TEXT NOT NULL DEFAULT 'todo',
  kind TEXT NOT NULL DEFAULT 'task',
  priority TEXT NOT NULL DEFAULT 'normal',
  position INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS memories (
  id INTEGER PRIMARY KEY,
  project_id INTEGER REFERENCES projects(id) ON DELETE CASCADE,
  content TEXT NOT NULL,
  tags TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS artifacts (
  id INTEGER PRIMARY KEY,
  project_id INTEGER NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
  title TEXT NOT NULL,
  kind TEXT NOT NULL DEFAULT 'markdown',
  content TEXT NOT NULL DEFAULT '',
  created_at TEXT NOT NULL,
  updated_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_artifacts_project ON artifacts(project_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_sessions_project ON sessions(project_id, updated_at);
CREATE INDEX IF NOT EXISTS idx_messages_session ON messages(session_id, id);
CREATE INDEX IF NOT EXISTS idx_cards_project ON cards(project_id, col, position);
CREATE INDEX IF NOT EXISTS idx_memories_project ON memories(project_id);
`

func OpenStore(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := migrate(db, migrations); err != nil {
		db.Close()
		return nil, err
	}
	st := &Store{db: db}
	if err := st.interruptRuns(); err != nil {
		db.Close()
		return nil, err
	}
	if err := st.seedTemplates(); err != nil {
		db.Close()
		return nil, err
	}
	if err := st.linkOldTasks(); err != nil {
		log.Printf("link old task chats: %v", err)
	}
	return st, nil
}

func migrate(db *sql.DB, steps []string) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema + runsSchema + attachSchema + depsSchema + templatesSchema + cardEventsSchema + agentNotesSchema + scheduleSchema); err != nil {
		return fmt.Errorf("update the database: %w", err)
	}
	for _, m := range steps {
		if _, err := tx.Exec(m); err != nil && !strings.Contains(err.Error(), "duplicate column") {
			return fmt.Errorf("update the database: %w", err)
		}
	}
	return tx.Commit()
}

var migrations = []string{
	`ALTER TABLE projects ADD COLUMN chrome INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE messages ADD COLUMN meta TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE projects ADD COLUMN my_setup INTEGER NOT NULL DEFAULT 1`,
	`ALTER TABLE projects ADD COLUMN default_agent TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sessions ADD COLUMN pinned INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sessions ADD COLUMN card_id INTEGER REFERENCES cards(id) ON DELETE SET NULL`,
	`ALTER TABLE runs ADD COLUMN seen INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE runs ADD COLUMN side INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE schedules ADD COLUMN trial INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE schedules ADD COLUMN post_card INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE schedule_runs ADD COLUMN card_id INTEGER REFERENCES cards(id) ON DELETE SET NULL`,
	`ALTER TABLE schedule_runs ADD COLUMN tokens INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE schedule_budgets ADD COLUMN monthly_tokens INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE cards ADD COLUMN origin TEXT NOT NULL DEFAULT ''`,
	`CREATE TABLE IF NOT EXISTS queued (
  id INTEGER PRIMARY KEY,
  session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  text TEXT NOT NULL,
  attachments TEXT NOT NULL DEFAULT '[]',
  created_at TEXT NOT NULL
)`,
	`ALTER TABLE sessions ADD COLUMN mem_seen INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE memories ADD COLUMN seq INTEGER NOT NULL DEFAULT 0`,
	`CREATE TABLE IF NOT EXISTS counters (name TEXT PRIMARY KEY, value INTEGER NOT NULL)`,
	`UPDATE memories SET seq = id + COALESCE((SELECT value FROM counters WHERE name='memory'), 0) WHERE seq=0`,
	`UPDATE counters SET value = (SELECT MAX(seq) FROM memories) WHERE name='memory' AND value < (SELECT MAX(seq) FROM memories)`,
	`ALTER TABLE cards ADD COLUMN done_at TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE cards ADD COLUMN run_agent TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE cards ADD COLUMN auto_pending INTEGER NOT NULL DEFAULT 0`,
	`UPDATE cards SET done_at=updated_at WHERE col='done' AND done_at=''`,
	`CREATE TRIGGER IF NOT EXISTS cards_done_insert AFTER INSERT ON cards WHEN NEW.col='done'
BEGIN UPDATE cards SET done_at=strftime('%Y-%m-%dT%H:%M:%SZ','now') WHERE id=NEW.id; END`,
	`CREATE TRIGGER IF NOT EXISTS cards_done_update AFTER UPDATE OF col ON cards WHEN (NEW.col='done') <> (OLD.col='done')
BEGIN UPDATE cards SET done_at=CASE WHEN NEW.col='done' THEN strftime('%Y-%m-%dT%H:%M:%SZ','now') ELSE '' END WHERE id=NEW.id; END`,
	`UPDATE runs SET seen=1 WHERE seen=0 AND card_id IS NULL AND NOT EXISTS (SELECT 1 FROM counters WHERE name='chat_unseen')`,
	`INSERT OR IGNORE INTO counters(name, value) VALUES ('chat_unseen', 1)`,
	`ALTER TABLE artifacts ADD COLUMN session_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL`,
	`ALTER TABLE sessions ADD COLUMN icon TEXT NOT NULL DEFAULT ''`,
	`CREATE TABLE IF NOT EXISTS sticky (
  id INTEGER PRIMARY KEY,
  text TEXT NOT NULL,
  done INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL
)`,
	`ALTER TABLE sticky ADD COLUMN remind_at TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sticky ADD COLUMN reminded INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sticky ADD COLUMN pos_x INTEGER NOT NULL DEFAULT -1`,
	`ALTER TABLE sticky ADD COLUMN pos_y INTEGER NOT NULL DEFAULT -1`,
	`ALTER TABLE sticky ADD COLUMN color TEXT NOT NULL DEFAULT ''`,
	`ALTER TABLE sticky ADD COLUMN size_w INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE sticky ADD COLUMN size_h INTEGER NOT NULL DEFAULT 0`,
	`ALTER TABLE projects ADD COLUMN chrome_mode TEXT NOT NULL DEFAULT ''`,
	`UPDATE projects SET emoji='' WHERE emoji IN ('📁','🌱','🌷','🌿','🌙','💧','☁️') AND NOT EXISTS (SELECT 1 FROM counters WHERE name='default_icons')`,
	`INSERT OR IGNORE INTO counters(name, value) VALUES ('default_icons', 1)`,
	`ALTER TABLE sessions ADD COLUMN parent_id INTEGER REFERENCES sessions(id) ON DELETE SET NULL`,
	`ALTER TABLE cards ADD COLUMN from_chat INTEGER REFERENCES sessions(id) ON DELETE SET NULL`,
}

func (s *Store) MemSeen(sessionID int64) int64 {
	var n int64
	_ = s.db.QueryRow(`SELECT mem_seen FROM sessions WHERE id=?`, sessionID).Scan(&n)
	return n
}

func (s *Store) SetMemSeen(sessionID, id int64) error {
	_, err := s.db.Exec(`UPDATE sessions SET mem_seen=? WHERE id=? AND mem_seen<?`, id, sessionID, id)
	return err
}

func now() string { return time.Now().UTC().Format(time.RFC3339) }

var ErrNotFound = errors.New("not found")

func (s *Store) Projects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT id,name,dir,emoji,permission_mode,model,chrome,chrome_mode,my_setup,default_agent,created_at FROM projects ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Dir, &p.Emoji, &p.PermissionMode, &p.Model, &p.Chrome, &p.ChromeMode, &p.MySetup, &p.DefaultAgent, &p.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) Project(id int64) (Project, error) {
	var p Project
	err := s.db.QueryRow(`SELECT id,name,dir,emoji,permission_mode,model,chrome,chrome_mode,my_setup,default_agent,created_at FROM projects WHERE id=?`, id).
		Scan(&p.ID, &p.Name, &p.Dir, &p.Emoji, &p.PermissionMode, &p.Model, &p.Chrome, &p.ChromeMode, &p.MySetup, &p.DefaultAgent, &p.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return p, ErrNotFound
	}
	return p, err
}

func (s *Store) SaveProject(p Project) (Project, error) {
	if p.PermissionMode == "" {
		p.PermissionMode = "acceptEdits"
	}
	if p.ID == 0 {
		p.CreatedAt = now()
		res, err := s.db.Exec(`INSERT INTO projects(name,dir,emoji,permission_mode,model,chrome,chrome_mode,my_setup,default_agent,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			p.Name, p.Dir, p.Emoji, p.PermissionMode, p.Model, p.Chrome, p.ChromeMode, p.MySetup, p.DefaultAgent, p.CreatedAt)
		if err != nil {
			return p, err
		}
		p.ID, _ = res.LastInsertId()
		return p, nil
	}
	_, err := s.db.Exec(`UPDATE projects SET name=?,dir=?,emoji=?,permission_mode=?,model=?,chrome=?,chrome_mode=?,my_setup=?,default_agent=? WHERE id=?`,
		p.Name, p.Dir, p.Emoji, p.PermissionMode, p.Model, p.Chrome, p.ChromeMode, p.MySetup, p.DefaultAgent, p.ID)
	if err != nil {
		return p, err
	}
	return s.Project(p.ID)
}

func (s *Store) DeleteProject(id int64) error {
	if _, err := s.db.Exec(`DELETE FROM agent_notes WHERE project_id=?`, id); err != nil {
		return err
	}
	_, err := s.db.Exec(`DELETE FROM projects WHERE id=?`, id)
	return err
}

func (s *Store) Sessions(projectID int64) ([]Session, error) {
	rows, err := s.db.Query(`SELECT `+sessionCols+` FROM sessions WHERE project_id=? ORDER BY updated_at DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var x Session
		if err := rows.Scan(x.fields()...); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) RecentSessions(projectID int64, since string, limit int, mainOnly bool) ([]Session, error) {
	rows, err := s.db.Query(`SELECT `+sessionCols+` FROM sessions WHERE project_id=? AND updated_at>=? AND (NOT ? OR card_id IS NULL OR pinned) ORDER BY updated_at DESC LIMIT ?`, projectID, since, mainOnly, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Session{}
	for rows.Next() {
		var x Session
		if err := rows.Scan(x.fields()...); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) CardCounts(projectID int64) (map[string]int, error) {
	rows, err := s.db.Query(`SELECT col, kind='bug' AND col<>'done', COUNT(*) FROM cards WHERE project_id=? GROUP BY col, kind='bug' AND col<>'done'`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var col string
		var bug bool
		var n int
		if err := rows.Scan(&col, &bug, &n); err != nil {
			return nil, err
		}
		out[col] += n
		if bug {
			out["bugs"] += n
		}
	}
	return out, rows.Err()
}

func (s *Store) Session(id int64) (Session, error) {
	var x Session
	err := s.db.QueryRow(`SELECT `+sessionCols+` FROM sessions WHERE id=?`, id).
		Scan(x.fields()...)
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

func (s *Store) CreateSession(projectID int64, title, agent string, cardID *int64) (Session, error) {
	t := now()
	res, err := s.db.Exec(`INSERT INTO sessions(project_id,title,agent,card_id,created_at,updated_at) VALUES(?,?,?,?,?,?)`, projectID, title, agent, cardID, t, t)
	if err != nil {
		return Session{}, err
	}
	id, _ := res.LastInsertId()
	return s.Session(id)
}

func (s *Store) SetSessionIcon(id int64, icon string) error {
	res, err := s.db.Exec(`UPDATE sessions SET icon=? WHERE id=?`, icon, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) PinSession(id int64, pinned bool) error {
	res, err := s.db.Exec(`UPDATE sessions SET pinned=? WHERE id=?`, pinned, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateSession(id int64, title, claudeID string) error {
	_, err := s.db.Exec(`UPDATE sessions SET
	  title=CASE WHEN ?<>'' THEN ? ELSE title END,
	  claude_id=CASE WHEN ?<>'' THEN ? ELSE claude_id END,
	  updated_at=? WHERE id=?`, title, title, claudeID, claudeID, now(), id)
	return err
}

func (s *Store) DeleteSession(id int64) error {
	s.pauseSchedulesForChat(id)
	_, err := s.db.Exec(`DELETE FROM sessions WHERE id=?`, id)
	return err
}

func (s *Store) Messages(sessionID int64) ([]Message, error) {
	rows, err := s.db.Query(`SELECT id,session_id,role,content,created_at,meta FROM messages WHERE session_id=? ORDER BY id`, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Message{}
	for rows.Next() {
		var m Message
		var meta string
		if err := rows.Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.CreatedAt, &meta); err != nil {
			return nil, err
		}
		if meta != "" {
			m.Meta = json.RawMessage(meta)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	atts, err := s.SessionAttachments(sessionID)
	if err != nil || len(atts) == 0 {
		return out, err
	}
	at := map[int64]int{}
	for i, m := range out {
		at[m.ID] = i
	}
	for _, x := range atts {
		if i, ok := at[*x.MessageID]; ok {
			out[i].Attachments = append(out[i].Attachments, x)
		}
	}
	return out, nil
}

func (s *Store) AddMessage(sessionID int64, role, content string) (Message, error) {
	m := Message{SessionID: sessionID, Role: role, Content: content, CreatedAt: now()}
	res, err := s.db.Exec(`INSERT INTO messages(session_id,role,content,created_at) VALUES(?,?,?,?)`, sessionID, role, content, m.CreatedAt)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	_, _ = s.db.Exec(`UPDATE sessions SET updated_at=? WHERE id=?`, m.CreatedAt, sessionID)
	return m, nil
}

func (s *Store) Message(id int64) (Message, error) {
	var m Message
	err := s.db.QueryRow(`SELECT id,session_id,role,content,created_at FROM messages WHERE id=?`, id).Scan(&m.ID, &m.SessionID, &m.Role, &m.Content, &m.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return m, ErrNotFound
	}
	return m, err
}

func (s *Store) SetMessageMeta(id int64, meta string) error {
	_, err := s.db.Exec(`UPDATE messages SET meta=? WHERE id=?`, meta, id)
	return err
}

func (s *Store) SetMessageRole(id int64, role string) error {
	_, err := s.db.Exec(`UPDATE messages SET role=? WHERE id=?`, role, id)
	return err
}

func (s *Store) UpdateMessage(id int64, content string) error {
	_, err := s.db.Exec(`UPDATE messages SET content=? WHERE id=?`, content, id)
	return err
}

func (s *Store) Cards(projectID int64) ([]Card, error) {
	rows, err := s.db.Query(`SELECT id,project_id,title,body,col,kind,priority,position,created_at,updated_at,run_agent,origin,from_chat FROM cards WHERE project_id=? ORDER BY col, position, id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Card{}
	for rows.Next() {
		var c Card
		if err := rows.Scan(&c.ID, &c.ProjectID, &c.Title, &c.Body, &c.Column, &c.Kind, &c.Priority, &c.Position, &c.CreatedAt, &c.UpdatedAt, &c.RunAgent, &c.Origin, &c.FromChat); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	return out, s.fillDeps(out)
}

func (s *Store) Card(id int64) (Card, error) {
	var c Card
	err := s.db.QueryRow(`SELECT id,project_id,title,body,col,kind,priority,position,created_at,updated_at,run_agent,origin,from_chat FROM cards WHERE id=?`, id).
		Scan(&c.ID, &c.ProjectID, &c.Title, &c.Body, &c.Column, &c.Kind, &c.Priority, &c.Position, &c.CreatedAt, &c.UpdatedAt, &c.RunAgent, &c.Origin, &c.FromChat)
	if errors.Is(err, sql.ErrNoRows) {
		return c, ErrNotFound
	}
	if err != nil {
		return c, err
	}
	one := []Card{c}
	if err := s.fillDeps(one); err != nil {
		return c, err
	}
	return one[0], nil
}

func validColumn(c string) bool { return slices.Contains(Columns, c) }

func (s *Store) SaveCard(c Card) (Card, error) {
	if c.Column == "" {
		c.Column = "todo"
	}
	if c.Kind == "" {
		c.Kind = "task"
	}
	if c.Priority == "" {
		c.Priority = "normal"
	}
	switch {
	case strings.TrimSpace(c.Title) == "":
		return c, invalid("title is required")
	case !validColumn(c.Column):
		return c, invalid("unknown column %q", c.Column)
	case !slices.Contains(Kinds, c.Kind):
		return c, invalid("unknown kind %q", c.Kind)
	case !slices.Contains(Priorities, c.Priority):
		return c, invalid("unknown priority %q", c.Priority)
	case c.RunAgent != "" && !slices.Contains(runAgents, c.RunAgent):
		return c, invalid("unknown agent %q", c.RunAgent)
	}
	t := now()
	s.depsMu.Lock()
	var deps []int64
	if c.WaitsFor != nil {
		var err error
		if deps, err = s.checkDeps(c, c.WaitsFor); err != nil {
			s.depsMu.Unlock()
			return c, err
		}
	}
	var old Card
	if c.ID != 0 {
		var err error
		if old, err = s.Card(c.ID); err != nil {
			s.depsMu.Unlock()
			return c, err
		}
	}
	id, err := s.writeCard(c, t, deps)
	s.depsMu.Unlock()
	if err != nil {
		return c, err
	}
	if c.ID != 0 {
		s.doneMoved(id, old.Column, c.Column)
	}
	saved, err := s.Card(id)
	if err == nil {
		s.logChanges(old, saved, c.ID == 0, c.WaitsFor != nil, c.By)
		s.maybeReady(saved)
	}
	return saved, err
}

func (s *Store) writeCard(c Card, t string, deps []int64) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	id := c.ID
	if id == 0 {
		_ = tx.QueryRow(`SELECT COALESCE(MAX(position),0)+1 FROM cards WHERE project_id=? AND col=?`, c.ProjectID, c.Column).Scan(&c.Position)
		res, err := tx.Exec(`INSERT INTO cards(project_id,title,body,col,kind,priority,position,created_at,updated_at,run_agent,origin,from_chat) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
			c.ProjectID, c.Title, c.Body, c.Column, c.Kind, c.Priority, c.Position, t, t, c.RunAgent, c.Origin, c.FromChat)
		if err != nil {
			return 0, err
		}
		id, _ = res.LastInsertId()
	} else if _, err := tx.Exec(`UPDATE cards SET title=?,body=?,col=?,kind=?,priority=?,position=?,run_agent=?,updated_at=? WHERE id=?`,
		c.Title, c.Body, c.Column, c.Kind, c.Priority, c.Position, c.RunAgent, t, id); err != nil {
		return 0, err
	}
	if deps != nil {
		if err := writeDeps(tx, id, deps); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (s *Store) doneMoved(id int64, from, to string) {
	if from != "done" && to == "done" && s.onDone != nil {
		s.onDone(id)
	}
}

func (s *Store) MoveCard(id int64, col string, position int) (Card, error) {
	return s.MoveCardBy(id, col, position, "")
}

func (s *Store) MoveCardBy(id int64, col string, position int, by string) (Card, error) {
	c, err := s.Card(id)
	if err != nil {
		return c, err
	}
	if !validColumn(col) {
		return c, invalid("unknown column %q", col)
	}
	tx, err := s.db.Begin()
	if err != nil {
		return c, err
	}
	defer tx.Rollback()
	rows, err := tx.Query(`SELECT id FROM cards WHERE project_id=? AND col=? AND id<>? ORDER BY position, id`, c.ProjectID, col, id)
	if err != nil {
		return c, err
	}
	var ids []int64
	for rows.Next() {
		var x int64
		_ = rows.Scan(&x)
		ids = append(ids, x)
	}
	rows.Close()
	if position < 0 || position > len(ids) {
		position = len(ids)
	}
	var from string
	if err := tx.QueryRow(`SELECT col FROM cards WHERE id=?`, id).Scan(&from); err != nil {
		return c, err
	}
	ids = append(ids[:position], append([]int64{id}, ids[position:]...)...)
	t := now()
	for i, x := range ids {
		if x == id {
			_, err = tx.Exec(`UPDATE cards SET col=?,position=?,updated_at=? WHERE id=?`, col, i, t, x)
		} else {
			_, err = tx.Exec(`UPDATE cards SET position=? WHERE id=?`, i, x)
		}
		if err != nil {
			return c, err
		}
	}
	if err := tx.Commit(); err != nil {
		return c, err
	}
	if from != col {
		s.LogCard(id, "moved", by, from+">"+col)
	}
	s.doneMoved(id, from, col)
	return s.Card(id)
}

func (s *Store) DeleteCard(id int64) error {
	waiting, _ := s.dependents(id)
	if _, err := s.db.Exec(`DELETE FROM cards WHERE id=?`, id); err != nil {
		return err
	}
	for _, w := range waiting {
		if c, err := s.Card(w); err == nil {
			s.maybeReady(c)
		}
	}
	return nil
}

func (s *Store) Memories(projectID int64, query string) ([]Memory, error) {
	q := `SELECT id,project_id,content,tags,created_at,seq FROM memories WHERE (project_id IS NULL OR project_id=?)`
	args := []any{projectID}
	for _, w := range strings.Fields(query) {
		q += ` AND (content LIKE ? OR tags LIKE ?)`
		like := "%" + w + "%"
		args = append(args, like, like)
	}
	q += ` ORDER BY project_id IS NULL, id DESC`
	rows, err := s.db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Memory{}
	for rows.Next() {
		var m Memory
		var pid sql.NullInt64
		if err := rows.Scan(&m.ID, &pid, &m.Content, &m.Tags, &m.CreatedAt, &m.Seq); err != nil {
			return nil, err
		}
		if pid.Valid {
			v := pid.Int64
			m.ProjectID = &v
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

func (s *Store) AddMemory(projectID *int64, content, tags string) (Memory, error) {
	m := Memory{ProjectID: projectID, Content: content, Tags: tags, CreatedAt: now()}
	tx, err := s.db.Begin()
	if err != nil {
		return m, err
	}
	defer tx.Rollback()
	if err := tx.QueryRow(`INSERT INTO counters(name,value) VALUES('memory', (SELECT COALESCE(MAX(seq),0)+1 FROM memories))
		ON CONFLICT(name) DO UPDATE SET value=value+1 RETURNING value`).Scan(&m.Seq); err != nil {
		return m, err
	}
	res, err := tx.Exec(`INSERT INTO memories(project_id,content,tags,created_at,seq) VALUES(?,?,?,?,?)`, projectID, content, tags, m.CreatedAt, m.Seq)
	if err != nil {
		return m, err
	}
	m.ID, _ = res.LastInsertId()
	return m, tx.Commit()
}

func (s *Store) DeleteMemory(id int64) error {
	_, err := s.db.Exec(`DELETE FROM memories WHERE id=?`, id)
	return err
}

func (s *Store) LastAssistant(sessionID int64) string {
	var c string
	_ = s.db.QueryRow(`SELECT content FROM messages WHERE session_id=? AND role='assistant' ORDER BY id DESC LIMIT 1`, sessionID).Scan(&c)
	return c
}

func (s *Store) Artifacts(projectID int64) ([]Artifact, error) {
	rows, err := s.db.Query(`SELECT id,project_id,title,kind,length(content),created_at,updated_at,session_id FROM artifacts WHERE project_id=? ORDER BY updated_at DESC, id DESC`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Artifact{}
	for rows.Next() {
		var x Artifact
		if err := rows.Scan(&x.ID, &x.ProjectID, &x.Title, &x.Kind, &x.Size, &x.CreatedAt, &x.UpdatedAt, &x.SessionID); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) Artifact(id int64) (Artifact, error) {
	var x Artifact
	err := s.db.QueryRow(`SELECT a.id,a.project_id,a.title,a.kind,a.content,a.created_at,a.updated_at,a.session_id,COALESCE(s.title,'') FROM artifacts a LEFT JOIN sessions s ON s.id=a.session_id WHERE a.id=?`, id).
		Scan(&x.ID, &x.ProjectID, &x.Title, &x.Kind, &x.Content, &x.CreatedAt, &x.UpdatedAt, &x.SessionID, &x.SessionTitle)
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	x.Size = len(x.Content)
	return x, err
}

func (s *Store) SaveArtifact(x Artifact) (Artifact, error) {
	x.Title = strings.TrimSpace(x.Title)
	if x.Title == "" {
		return x, invalid("title is required")
	}
	if x.Kind == "" {
		x.Kind = "markdown"
	}
	if !slices.Contains(ArtifactKinds, x.Kind) {
		return x, invalid("kind must be one of %s", strings.Join(ArtifactKinds, ", "))
	}
	if len(x.Content) > maxArtifact {
		return x, invalid("content is larger than %d KB", maxArtifact>>10)
	}
	x.Size = len(x.Content)
	x.UpdatedAt = now()
	if x.ID == 0 {
		x.CreatedAt = x.UpdatedAt
		res, err := s.db.Exec(`INSERT INTO artifacts(project_id,title,kind,content,created_at,updated_at,session_id) VALUES(?,?,?,?,?,?,?)`, x.ProjectID, x.Title, x.Kind, x.Content, x.CreatedAt, x.UpdatedAt, x.SessionID)
		if err != nil {
			return x, err
		}
		x.ID, _ = res.LastInsertId()
		return x, nil
	}
	res, err := s.db.Exec(`UPDATE artifacts SET title=?,kind=?,content=?,updated_at=?,session_id=COALESCE(session_id,?) WHERE id=? AND project_id=?`, x.Title, x.Kind, x.Content, x.UpdatedAt, x.SessionID, x.ID, x.ProjectID)
	if err != nil {
		return x, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return x, ErrNotFound
	}
	return s.Artifact(x.ID)
}

func (s *Store) DeleteArtifact(id int64) error {
	_, err := s.db.Exec(`DELETE FROM artifacts WHERE id=?`, id)
	return err
}
