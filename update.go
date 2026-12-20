package main

import (
	"archive/tar"
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

var (
	githubURL   = "https://github.com"
	releaseRepo = "yethusoe91/Khinetic"
	httpClient  = &http.Client{Timeout: 5 * time.Minute}
)

const (
	maxDownload   = 200 << 20
	progressEnv   = "KHINETIC_UPDATE_PROGRESS"
	progressEvery = 250 * time.Millisecond
)

type downloadProgress struct {
	Got   int64 `json:"got"`
	Total int64 `json:"total"`
}

func progressWriter(path string) func(got, total int64) {
	if path == "" {
		return nil
	}
	var last time.Time
	return func(got, total int64) {
		if got < total && time.Since(last) < progressEvery {
			return
		}
		last = time.Now()
		b, _ := json.Marshal(downloadProgress{Got: got, Total: total})
		_ = os.WriteFile(path, b, 0o600)
	}
}

type countingReader struct {
	r        io.Reader
	got      int64
	total    int64
	progress func(got, total int64)
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.got += int64(n)
	if n > 0 {
		c.progress(c.got, c.total)
	}
	return n, err
}

type updateOpts struct {
	force     bool
	exe       string
	reinstall func(exe string, args []string) error
}

func updateCommand(args []string) error {
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	force := fs.Bool("force", false, "update even if agents are working or this version is current")
	if err := fs.Parse(args); err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return err
	}
	return selfUpdate(updateOpts{force: *force, exe: exe, reinstall: func(exe string, args []string) error {
		cmd := exec.Command(exe, append([]string{"install"}, args...)...)
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		return cmd.Run()
	}})
}

func selfUpdate(o updateOpts) error {
	tag, err := latestTag()
	if err != nil {
		return err
	}
	if tag == version && !o.force {
		fmt.Printf("Khinetic %s is up to date.\n", version)
		return nil
	}
	raw, plistErr := os.ReadFile(agentPath())
	installed := plistErr == nil
	if installed && !o.force {
		n, err := workingAgents(plistArg(raw, "-addr"))
		if err != nil {
			return fmt.Errorf("could not check whether agents are working (%w); try again or run khinetic update -force", err)
		}
		if n > 0 {
			return fmt.Errorf("%d agent(s) are working; wait for them to finish or run khinetic update -force", n)
		}
	}
	asset := "khinetic-darwin-" + runtime.GOARCH + ".tar.gz"
	base := fmt.Sprintf("%s/%s/releases/download/%s/", githubURL, releaseRepo, tag)
	fmt.Printf("Downloading Khinetic %s…\n", tag)
	sums, err := download(base + "checksums.txt")
	if err != nil {
		return err
	}
	progressPath := os.Getenv(progressEnv)
	if progressPath != "" {
		defer os.Remove(progressPath)
	}
	archive, err := downloadWith(base+asset, progressWriter(progressPath))
	if err != nil {
		return err
	}
	if err := verifySum(sums, asset, archive); err != nil {
		return err
	}
	bin, err := extractBinary(archive)
	if err != nil {
		return err
	}
	prev, err := os.ReadFile(o.exe)
	if err != nil {
		return fmt.Errorf("read %s: %w", o.exe, err)
	}
	if err := replaceFile(o.exe, bin); err != nil {
		return fmt.Errorf("replace %s: %w", o.exe, err)
	}
	fmt.Printf("Updated %s from %s to %s.\n", o.exe, version, tag)
	if !installed {
		fmt.Println("Restart Khinetic to use the new version.")
		return nil
	}
	var args []string
	for _, f := range []string{"-addr", "-data", "-host"} {
		if v := plistArg(raw, f); v != "" {
			args = append(args, f, v)
		}
	}
	args = append(args, "-no-open")
	startErr := o.reinstall(o.exe, args)
	if startErr == nil {
		return nil
	}
	fmt.Printf("Khinetic %s did not start (%v). Putting %s back…\n", tag, startErr, version)
	dataDir := plistArg(raw, "-data")
	if dataDir == "" {
		dataDir = defaultDataDir()
	}
	if err := replaceFile(o.exe, prev); err != nil {
		return fmt.Errorf("Khinetic %s did not start, and %s could not be put back: %w", tag, version, err)
	}
	if err := o.reinstall(o.exe, args); err != nil {
		return fmt.Errorf("Khinetic %s did not start, and %s did not start again after putting it back: %w", tag, version, err)
	}
	msg := fmt.Sprintf("Khinetic %s did not start, so %s was put back. Details are in khinetic.log.", tag, version)
	_ = os.WriteFile(filepath.Join(dataDir, updateFailedFile), []byte(msg), 0o600)
	return fmt.Errorf("Khinetic %s did not start, so %s was put back and is running: %w", tag, version, startErr)
}

func latestTag() (string, error) {
	client := &http.Client{Timeout: 30 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(fmt.Sprintf("%s/%s/releases/latest", githubURL, releaseRepo))
	if err != nil {
		return "", fmt.Errorf("check for updates: %w", err)
	}
	res.Body.Close()
	loc := res.Header.Get("Location")
	if res.StatusCode/100 != 3 || !strings.Contains(loc, "/releases/tag/") {
		return "", fmt.Errorf("no Khinetic release found at %s/%s (is the repository public?)", githubURL, releaseRepo)
	}
	tag := path.Base(loc)
	if tag == "" || tag == "." || tag == "/" {
		return "", errors.New("could not read the latest release tag")
	}
	return tag, nil
}

func download(url string) ([]byte, error) {
	return downloadWith(url, nil)
}

func downloadWith(url string, progress func(got, total int64)) ([]byte, error) {
	res, err := httpClient.Get(url)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download %s: %s", url, res.Status)
	}
	var body io.Reader = res.Body
	if progress != nil {
		body = &countingReader{r: res.Body, total: max(res.ContentLength, 0), progress: progress}
	}
	data, err := io.ReadAll(io.LimitReader(body, maxDownload+1))
	if err != nil {
		return nil, err
	}
	if len(data) > maxDownload {
		return nil, fmt.Errorf("download %s: too large", url)
	}
	return data, nil
}

func verifySum(sums []byte, name string, data []byte) error {
	sc := bufio.NewScanner(bytes.NewReader(sums))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == name {
			got := sha256.Sum256(data)
			if !strings.EqualFold(f[0], hex.EncodeToString(got[:])) {
				return fmt.Errorf("checksum mismatch for %s; not installing it", name)
			}
			return nil
		}
	}
	return fmt.Errorf("%s is not listed in checksums.txt", name)
}

func extractBinary(archive []byte) ([]byte, error) {
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		return nil, err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return nil, errors.New("the release archive has no khinetic binary")
		}
		if err != nil {
			return nil, err
		}
		if h.Typeflag == tar.TypeReg && path.Base(h.Name) == "khinetic" {
			return io.ReadAll(io.LimitReader(tr, maxDownload))
		}
	}
}

func replaceFile(dst string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".khinetic-update-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp.Name(), 0o755); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), dst)
}

func workingAgents(addr string) (int, error) {
	if addr == "" {
		return 0, nil
	}
	client := &http.Client{Timeout: 3 * time.Second}
	res, err := client.Get("http://" + addr + "/api/floor")
	if errors.Is(err, syscall.ECONNREFUSED) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("Khinetic answered %s", res.Status)
	}
	var floor []struct {
		Agents []struct {
			State string `json:"state"`
		} `json:"agents"`
	}
	if err := json.NewDecoder(res.Body).Decode(&floor); err != nil {
		return 0, err
	}
	n := 0
	for _, p := range floor {
		for _, a := range p.Agents {
			if a.State == "working" {
				n++
			}
		}
	}
	return n, nil
}
