package main

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	maxUpload      = 10 << 20
	maxAttachments = 6
)

const attachSchema = `
CREATE TABLE IF NOT EXISTS attachments (
  id INTEGER PRIMARY KEY,
  session_id INTEGER NOT NULL REFERENCES sessions(id) ON DELETE CASCADE,
  message_id INTEGER REFERENCES messages(id) ON DELETE SET NULL,
  name TEXT NOT NULL,
  mime TEXT NOT NULL,
  size INTEGER NOT NULL,
  path TEXT NOT NULL,
  created_at TEXT NOT NULL
);
CREATE INDEX IF NOT EXISTS idx_attachments_session ON attachments(session_id, message_id);
`

type Attachment struct {
	ID        int64  `json:"id"`
	SessionID int64  `json:"session_id"`
	MessageID *int64 `json:"message_id,omitempty"`
	Name      string `json:"name"`
	Mime      string `json:"mime"`
	Size      int64  `json:"size"`
	Path      string `json:"-"`
	CreatedAt string `json:"created_at"`
}

var inlineImages = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

const attCols = `id,session_id,message_id,name,mime,size,path,created_at`

func scanAttachments(rows interface {
	Next() bool
	Scan(...any) error
	Err() error
	Close() error
}) ([]Attachment, error) {
	defer rows.Close()
	out := []Attachment{}
	for rows.Next() {
		var x Attachment
		if err := rows.Scan(&x.ID, &x.SessionID, &x.MessageID, &x.Name, &x.Mime, &x.Size, &x.Path, &x.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Store) AddAttachment(x Attachment) (Attachment, error) {
	x.CreatedAt = now()
	res, err := s.db.Exec(`INSERT INTO attachments(session_id,name,mime,size,path,created_at) VALUES(?,?,?,?,?,?)`,
		x.SessionID, x.Name, x.Mime, x.Size, x.Path, x.CreatedAt)
	if err != nil {
		return x, err
	}
	x.ID, _ = res.LastInsertId()
	return x, nil
}

func (s *Store) Attachment(id int64) (Attachment, error) {
	rows, err := s.db.Query(`SELECT `+attCols+` FROM attachments WHERE id=?`, id)
	if err != nil {
		return Attachment{}, err
	}
	xs, err := scanAttachments(rows)
	if err != nil {
		return Attachment{}, err
	}
	if len(xs) == 0 {
		return Attachment{}, ErrNotFound
	}
	return xs[0], nil
}

func (s *Store) SessionAttachments(sessionID int64) ([]Attachment, error) {
	rows, err := s.db.Query(`SELECT `+attCols+` FROM attachments WHERE session_id=? AND message_id IS NOT NULL ORDER BY id`, sessionID)
	if err != nil {
		return nil, err
	}
	return scanAttachments(rows)
}

func (s *Store) PendingAttachments(sessionID int64, ids []int64) ([]Attachment, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	if len(ids) > maxAttachments {
		return nil, invalid("attach at most %d files to one message", maxAttachments)
	}
	out := make([]Attachment, 0, len(ids))
	seen := map[int64]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		x, err := s.Attachment(id)
		if err != nil || x.SessionID != sessionID || x.MessageID != nil {
			return nil, invalid("attachment %d is not waiting to be sent in this chat", id)
		}
		out = append(out, x)
	}
	return out, nil
}

func (s *Store) LinkAttachments(messageID int64, xs []Attachment) error {
	for _, x := range xs {
		if _, err := s.db.Exec(`UPDATE attachments SET message_id=? WHERE id=?`, messageID, x.ID); err != nil {
			return err
		}
	}
	return nil
}

var unsafeName = regexp.MustCompile(`[^\p{L}\p{M}\p{N}._ -]+`)

func cleanName(name string) string {
	name = filepath.Base(strings.ReplaceAll(name, `\`, "/"))
	name = strings.TrimSpace(unsafeName.ReplaceAllString(name, "_"))
	name = strings.TrimLeft(name, ".")
	if r := []rune(name); len(r) > 80 {
		ext := filepath.Ext(name)
		if len([]rune(ext)) > 10 {
			ext = ""
		}
		name = string(r[:80-len([]rune(ext))]) + ext
	}
	if name == "" || name == "." {
		name = "file"
	}
	return name
}

var extTypes = map[string]string{
	".json": "application/json", ".har": "application/json", ".csv": "text/csv", ".md": "text/markdown",
	".xml": "application/xml", ".yaml": "text/yaml", ".yml": "text/yaml", ".zip": "application/zip",
	".mp4": "video/mp4", ".mov": "video/quicktime",
}

func looksText(head []byte) bool {
	for cut := 0; cut < utf8.UTFMax && len(head) > 0; cut++ {
		if utf8.Valid(head) {
			return true
		}
		head = head[:len(head)-1]
	}
	return utf8.Valid(head)
}

func sniffMime(name string, head []byte) string {
	if m := http.DetectContentType(head); inlineImages[m] || m == "application/pdf" {
		return m
	}
	if m, ok := extTypes[strings.ToLower(filepath.Ext(name))]; ok {
		return m
	}
	if looksText(head) {
		return "text/plain"
	}
	return "application/octet-stream"
}

func attachDir(dataDir string, projectID, sessionID int64) string {
	return filepath.Join(dataDir, "attachments", fmt.Sprint(projectID), fmt.Sprint(sessionID))
}

func attachmentNote(xs []Attachment) string {
	var b strings.Builder
	b.WriteString("\n\nThe user attached these files. Open each with the Read tool before you answer:\n")
	for _, x := range xs {
		fmt.Fprintf(&b, "- %s (%s, %s)\n", x.Path, x.Mime, humanSize(x.Size))
	}
	return b.String()
}

func humanSize(n int64) string {
	switch {
	case n >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(n)/(1<<20))
	case n >= 1<<10:
		return fmt.Sprintf("%d KB", n>>10)
	}
	return fmt.Sprintf("%d B", n)
}

func (a *App) uploadAttachment(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	s, err := a.store.Session(id)
	if err != nil {
		fail(w, err)
		return
	}
	name := cleanName(r.URL.Query().Get("name"))
	dir := attachDir(a.runner.dataDir, s.ProjectID, s.ID)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		fail(w, err)
		return
	}
	f, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		fail(w, err)
		return
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	n, err := io.Copy(f, io.LimitReader(r.Body, maxUpload+1))
	cerr := f.Close()
	var mbe *http.MaxBytesError
	switch {
	case errors.As(err, &mbe) || n > maxUpload:
		http.Error(w, "file is larger than 10 MB", http.StatusRequestEntityTooLarge)
		return
	case err != nil || cerr != nil:
		bad(w, "upload failed")
		return
	case n == 0:
		bad(w, "file is empty")
		return
	}
	head := make([]byte, 512)
	if rf, err := os.Open(tmp); err == nil {
		k, _ := io.ReadFull(rf, head)
		head = head[:k]
		rf.Close()
	}
	x, err := a.store.AddAttachment(Attachment{SessionID: s.ID, Name: name, Mime: sniffMime(name, head), Size: n, Path: tmp})
	if err != nil {
		fail(w, err)
		return
	}
	final := filepath.Join(dir, fmt.Sprintf("%d-%s", x.ID, name))
	if err := os.Rename(tmp, final); err != nil {
		fail(w, err)
		return
	}
	if _, err := a.store.db.Exec(`UPDATE attachments SET path=? WHERE id=?`, final, x.ID); err != nil {
		fail(w, err)
		return
	}
	x.Path = final
	writeJSON(w, x)
}

func (a *App) serveAttachment(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	x, err := a.store.Attachment(id)
	if err != nil {
		fail(w, err)
		return
	}
	f, err := os.Open(x.Path)
	if err != nil {
		fail(w, ErrNotFound)
		return
	}
	defer f.Close()
	h := w.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Content-Security-Policy", "sandbox; default-src 'none'")
	h.Set("Cache-Control", "private, max-age=3600")
	if inlineImages[x.Mime] {
		h.Set("Content-Type", x.Mime)
		h.Set("Content-Disposition", mime.FormatMediaType("inline", map[string]string{"filename": x.Name}))
	} else {
		h.Set("Content-Type", "application/octet-stream")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": x.Name}))
	}
	st, _ := f.Stat()
	http.ServeContent(w, r, "", st.ModTime(), f)
}

func (a *App) removeAttachmentFiles(projectID, sessionID int64) {
	dir := filepath.Join(a.runner.dataDir, "attachments", fmt.Sprint(projectID))
	if sessionID != 0 {
		dir = attachDir(a.runner.dataDir, projectID, sessionID)
	}
	_ = os.RemoveAll(dir)
}
