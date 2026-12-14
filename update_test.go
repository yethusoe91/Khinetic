package main

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func tarGz(t *testing.T, name string, body []byte) []byte {
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	_ = tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write(body)
	tw.Close()
	gz.Close()
	return buf.Bytes()
}

type fakeRelease struct {
	tag     string
	archive []byte
	sums    string
	floor   string
}

func serveRelease(t *testing.T, r *fakeRelease) {
	asset := "khinetic-darwin-" + runtime.GOARCH + ".tar.gz"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, q *http.Request) {
		switch q.URL.Path {
		case "/o/r/releases/latest":
			if r.tag == "" {
				http.NotFound(w, q)
				return
			}
			http.Redirect(w, q, "/o/r/releases/tag/"+r.tag, http.StatusFound)
		case "/o/r/releases/download/" + r.tag + "/" + asset:
			w.Write(r.archive)
		case "/o/r/releases/download/" + r.tag + "/checksums.txt":
			w.Write([]byte(r.sums))
		case "/api/floor":
			w.Write([]byte(r.floor))
		default:
			http.NotFound(w, q)
		}
	}))
	t.Cleanup(srv.Close)
	oldURL, oldRepo := githubURL, releaseRepo
	githubURL, releaseRepo = srv.URL, "o/r"
	t.Cleanup(func() { githubURL, releaseRepo = oldURL, oldRepo })
	r.floor = strings.TrimPrefix(srv.URL, "http://")
}

func newRelease(t *testing.T, tag string, bin []byte) *fakeRelease {
	archive := tarGz(t, "khinetic", bin)
	sum := sha256.Sum256(archive)
	return &fakeRelease{tag: tag, archive: archive, sums: fmt.Sprintf("%s  khinetic-darwin-%s.tar.gz\n", hex.EncodeToString(sum[:]), runtime.GOARCH)}
}

func oldExe(t *testing.T) string {
	exe := filepath.Join(t.TempDir(), "khinetic")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	return exe
}

func TestUpdateReplacesBinaryAndReinstalls(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v9.9.9", []byte("new binary"))
	serveRelease(t, rel)
	addr := rel.floor
	rel.floor = `[{"agents":[{"state":"idle"}]}]`
	exe := oldExe(t)

	if err := selfUpdate(updateOpts{exe: exe, reinstall: func(string, []string) error { t.Fatal("no agent installed"); return nil }}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "new binary" {
		t.Fatalf("exe = %q", got)
	}
	if st, _ := os.Stat(exe); st.Mode().Perm() != 0o755 {
		t.Fatalf("mode %o", st.Mode().Perm())
	}

	_ = os.MkdirAll(filepath.Dir(agentPath()), 0o755)
	cfg := config{addr: addr, dataDir: "/tmp/kd", host: "khinetic.localhost"}
	if err := os.WriteFile(agentPath(), []byte(agentPlist(exe, cfg, "/bin")), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	if err := selfUpdate(updateOpts{exe: exe, reinstall: func(_ string, args []string) error { got = args; return nil }}); err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, " ") != "-addr "+addr+" -data /tmp/kd -host khinetic.localhost -no-open" {
		t.Fatalf("reinstall args %v", got)
	}

	rel.floor = `[{"agents":[{"state":"working"},{"state":"idle"}]}]`
	if err := selfUpdate(updateOpts{exe: exe, reinstall: func(string, []string) error { return nil }}); err == nil || !strings.Contains(err.Error(), "1 agent(s) are working") {
		t.Fatalf("want working refusal, got %v", err)
	}
	if err := selfUpdate(updateOpts{force: true, exe: exe, reinstall: func(string, []string) error { return nil }}); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateRefusesBadChecksumAndMissingRelease(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v9.9.9", []byte("evil"))
	rel.sums = strings.Repeat("0", 64) + "  khinetic-darwin-" + runtime.GOARCH + ".tar.gz\n"
	serveRelease(t, rel)
	exe := oldExe(t)
	if err := selfUpdate(updateOpts{exe: exe}); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("want checksum error, got %v", err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatal("binary replaced despite bad checksum")
	}
	rel.tag = ""
	if err := selfUpdate(updateOpts{exe: exe}); err == nil || !strings.Contains(err.Error(), "is the repository public") {
		t.Fatalf("want missing release error, got %v", err)
	}
}

func TestUpdateSkipsCurrentVersion(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	rel := newRelease(t, "v1.2.3", []byte("new"))
	serveRelease(t, rel)
	old := version
	version = "v1.2.3"
	t.Cleanup(func() { version = old })
	exe := oldExe(t)
	if err := selfUpdate(updateOpts{exe: exe}); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(exe); string(got) != "old" {
		t.Fatal("current version was replaced")
	}
}

func TestAppBundle(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if err := writeApp("http://khinetic.localhost:7799"); err != nil {
		t.Fatal(err)
	}
	root := appPath()
	if out, err := exec.Command("plutil", "-lint", filepath.Join(root, "Contents", "Info.plist")).CombinedOutput(); err != nil {
		t.Fatalf("plist: %s", out)
	}
	launcher := filepath.Join(root, "Contents", "MacOS", "Khinetic")
	raw, _ := os.ReadFile(launcher)
	if st, _ := os.Stat(launcher); st.Mode().Perm()&0o111 == 0 || !strings.Contains(string(raw), "open 'http://khinetic.localhost:7799'") || !strings.Contains(string(raw), "kickstart") {
		t.Fatalf("launcher:\n%s", raw)
	}
	icns, _ := os.ReadFile(filepath.Join(root, "Contents", "Resources", "AppIcon.icns"))
	if string(icns[:4]) != "icns" || int(binary.BigEndian.Uint32(icns[4:8])) != len(icns) {
		t.Fatal("bad icns header")
	}
	set := filepath.Join(t.TempDir(), "x.iconset")
	if out, err := exec.Command("iconutil", "-c", "iconset", "-o", set, filepath.Join(root, "Contents", "Resources", "AppIcon.icns")).CombinedOutput(); err != nil {
		t.Fatalf("iconutil: %s", out)
	}
	if err := writeApp("http://khinetic.localhost:7799"); err != nil {
		t.Fatal("rewrite:", err)
	}
	if err := removeApp(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("app not removed")
	}
}

func TestDownloadWritesProgress(t *testing.T) {
	body := strings.Repeat("x", 3000)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", fmt.Sprint(len(body)))
		_, _ = io.WriteString(w, body)
	}))
	defer srv.Close()
	path := filepath.Join(t.TempDir(), updateProgressFile)
	data, err := downloadWith(srv.URL, progressWriter(path))
	if err != nil || len(data) != len(body) {
		t.Fatalf("download: %v %d", err, len(data))
	}
	var p downloadProgress
	raw, err := os.ReadFile(path)
	if err != nil || json.Unmarshal(raw, &p) != nil {
		t.Fatalf("progress file: %v %s", err, raw)
	}
	if p.Got != int64(len(body)) || p.Total != int64(len(body)) {
		t.Fatalf("progress %+v", p)
	}
	if progressWriter("") != nil {
		t.Fatal("no path should mean no progress")
	}
}
