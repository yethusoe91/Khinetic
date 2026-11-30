package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var pngHead = []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01\x00\x00\x00\x01\x08\x06\x00\x00\x00\x1f\x15\xc4\x89")

func upload(t *testing.T, h http.Handler, sid int64, name string, body []byte) resp {
	t.Helper()
	return do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/attachments?name=%s", sid, name), body)
}

func TestAttachmentsReachTheAgent(t *testing.T) {
	rec := filepath.Join(t.TempDir(), "rec")
	t.Setenv("KHINETIC_TEST_REC", rec)
	fakeClaude(t, `head -n 1 > "$KHINETIC_TEST_REC.stdin"
printf '%s\n' "$@" > "$KHINETIC_TEST_REC.args"
echo '{"type":"result","session_id":"fa","result":"seen"}'
`)
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)

	var img, log Attachment
	upload(t, h, s.ID, "shot%20one.png", pngHead).json(t, &img)
	upload(t, h, s.ID, "..%2F..%2Fapp.log", []byte("ERROR boom\n")).json(t, &log)
	if img.Mime != "image/png" || img.Name != "shot one.png" || log.Mime != "text/plain" || log.Name != "app.log" {
		t.Fatalf("uploads: %+v %+v", img, log)
	}
	dir := attachDir(a.runner.dataDir, p.ID, s.ID)
	if got, _ := a.store.Attachment(log.ID); filepath.Dir(got.Path) != dir {
		t.Fatalf("path escaped the session folder: %s", got.Path)
	}

	r := do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/messages", s.ID), map[string]any{"text": "", "attachments": []int64{img.ID, log.ID}})
	if r.Code != 200 || !strings.Contains(string(r.Body), `"ok":true`) {
		t.Fatalf("chat: %d %s", r.Code, r.Body)
	}
	raw, _ := os.ReadFile(rec + ".stdin")
	stdin := promptOf(t, raw)
	args, _ := os.ReadFile(rec + ".args")
	if !strings.Contains(stdin, "Look at the attached files.") || !strings.Contains(stdin, filepath.Join(dir, fmt.Sprintf("%d-shot one.png", img.ID))) {
		t.Fatalf("prompt: %s", stdin)
	}
	if !strings.Contains(string(args), "--add-dir\n"+dir+"\n") {
		t.Fatalf("args: %s", args)
	}

	var msgs struct{ Messages []Message }
	do(t, h, "GET", fmt.Sprintf("/api/sessions/%d/messages", s.ID), nil).json(t, &msgs)
	u := msgs.Messages[0]
	if u.Role != "user" || u.Content != "" || len(u.Attachments) != 2 || strings.Contains(string(mustJSON(t, u)), dir) {
		t.Fatalf("user message: %+v", u)
	}
	if got, _ := a.store.Session(s.ID); got.Title != "shot one.png" {
		t.Fatalf("title: %q", got.Title)
	}

	r = do(t, h, "POST", fmt.Sprintf("/api/sessions/%d/messages", s.ID), map[string]any{"text": "again", "attachments": []int64{img.ID}})
	if r.Code != 400 {
		t.Fatalf("reused attachment: %d %s", r.Code, r.Body)
	}

	if code := do(t, h, "DELETE", fmt.Sprintf("/api/sessions/%d", s.ID), nil).Code; code != 200 {
		t.Fatalf("delete: %d", code)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("files kept after delete: %v", err)
	}
}

func TestServeAttachment(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "c", "qa", nil)
	var img, page Attachment
	upload(t, h, s.ID, "a.png", pngHead).json(t, &img)
	upload(t, h, s.ID, "x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"><script>alert(1)</script></svg>`)).json(t, &page)

	req := localRequest("GET", fmt.Sprintf("/api/attachments/%d", img.ID), nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != 200 || w.Header().Get("Content-Type") != "image/png" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "inline") || !bytes.Equal(w.Body.Bytes(), pngHead) {
		t.Fatalf("png: %d %v", w.Code, w.Header())
	}
	req = localRequest("GET", fmt.Sprintf("/api/attachments/%d", page.ID), nil)
	w = httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Header().Get("Content-Type") != "application/octet-stream" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") ||
		w.Header().Get("X-Content-Type-Options") != "nosniff" || !strings.Contains(w.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("svg must download, not render: %v", w.Header())
	}
}

func TestUploadLimits(t *testing.T) {
	a := newTestApp(t)
	srv := httptest.NewServer(a.routes())
	defer srv.Close()
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "c", "qa", nil)
	post := func(body io.Reader) int {
		req, _ := http.NewRequest("POST", fmt.Sprintf("%s/api/sessions/%d/attachments?name=big.bin", srv.URL, s.ID), body)
		req.Header.Set("Origin", srv.URL)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	if code := post(bytes.NewReader(bytes.Repeat([]byte("a"), 2<<20))); code != 200 {
		t.Fatalf("2 MB upload: %d", code)
	}
	if code := post(bytes.NewReader(bytes.Repeat([]byte("a"), maxUpload+10))); code != 413 {
		t.Fatalf("oversize upload: %d", code)
	}
	if code := post(bytes.NewReader(nil)); code != 400 {
		t.Fatalf("empty upload: %d", code)
	}
	ids := make([]int64, maxAttachments+1)
	r := do(t, a.routes(), "POST", fmt.Sprintf("/api/sessions/%d/messages", s.ID), map[string]any{"text": "x", "attachments": ids})
	if r.Code != 400 {
		t.Fatalf("too many: %d", r.Code)
	}
}

func TestCleanName(t *testing.T) {
	for in, want := range map[string]string{
		"../../etc/passwd":                "passwd",
		`C:\Users\a\b.txt`:                "b.txt",
		".hidden":                         "hidden",
		"":                                "file",
		"a<b>|c.log":                      "a_b_c.log",
		"ภาพหน้าจอ.png":                   "ภาพหน้าจอ.png",
		strings.Repeat("x", 100) + ".png": strings.Repeat("x", 76) + ".png",
	} {
		if got := cleanName(in); got != want {
			t.Errorf("cleanName(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestSniffMime(t *testing.T) {
	thai := []byte(strings.Repeat("ก", 171))
	for _, c := range []struct {
		name string
		head []byte
		want string
	}{
		{"app.log", []byte("ERROR boom\n"), "text/plain"},
		{"trace.har", []byte(`{"log":{}}`), "application/json"},
		{"a.png", pngHead, "image/png"},
		{"x.svg", []byte(`<svg xmlns="http://www.w3.org/2000/svg"></svg>`), "text/plain"},
		{"page.html", []byte("<html><script>x</script></html>"), "text/plain"},
		{"cut.txt", thai[:512], "text/plain"},
		{"blob.bin", []byte{0xff, 0xfe, 0x00, 0x01, 0x80, 0x81, 0xc0, 0xc1}, "application/octet-stream"},
	} {
		if got := sniffMime(c.name, c.head); got != c.want {
			t.Errorf("sniffMime(%q) = %q, want %q", c.name, got, c.want)
		}
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
