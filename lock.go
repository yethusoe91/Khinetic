package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

var errAlreadyRunning = errors.New("khinetic is already running with this data folder")

const exitAlreadyRunning = 3

type dataLock struct {
	f   *os.File
	dir string
}

func lockData(dir string) (*dataLock, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "khinetic.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			if u := runningURL(dir); u != "" {
				return nil, fmt.Errorf("%w at %s", errAlreadyRunning, u)
			}
			return nil, errAlreadyRunning
		}
		return nil, err
	}
	return &dataLock{f: f, dir: dir}, nil
}

func urlFile(dir string) string { return filepath.Join(dir, "url") }

func runningURL(dir string) string {
	b, err := os.ReadFile(urlFile(dir))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(b))
}

func (l *dataLock) publish(url string) error {
	return os.WriteFile(urlFile(l.dir), []byte(url+"\n"), 0o600)
}

func (l *dataLock) release() {
	_ = os.Remove(urlFile(l.dir))
	_ = syscall.Flock(int(l.f.Fd()), syscall.LOCK_UN)
	l.f.Close()
}
