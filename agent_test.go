package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

func fakeClaude(t *testing.T, script string) {
	t.Helper()
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "claude"), []byte("#!/bin/sh\n"+script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestRunStreamsAndStores(t *testing.T) {
	fakeClaude(t, `head -n 1 >/dev/null
echo '{"type":"system","session_id":"fake-1"}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"Hello "}}}'
echo '{"type":"stream_event","event":{"type":"content_block_delta","delta":{"type":"text_delta","text":"there"}}}'
echo '{"type":"assistant","message":{"content":[{"type":"tool_use","name":"mcp__khinetic__board_add","input":{"title":"New card"}}]}}'
echo '{"type":"result","session_id":"fake-1","result":"Hello there"}'
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "New chat", "qa", nil)
	var chunks []string
	err := a.runner.Run(context.Background(), s, "please say hello", func(ev string, data any) {
		if ev == "chunk" {
			chunks = append(chunks, data.(map[string]string)["text"])
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(chunks, "") != "Hello there" {
		t.Fatalf("chunks: %q", chunks)
	}
	got, _ := a.store.Session(s.ID)
	if got.ClaudeID != "fake-1" || got.Title != "please say hello" {
		t.Fatalf("session: %+v", got)
	}
	ms, _ := a.store.Messages(s.ID)
	roles := []string{}
	for _, m := range ms {
		roles = append(roles, m.Role)
	}
	if strings.Join(roles, ",") != "user,assistant,tool" || ms[2].Content != "board add · New card" || ms[1].Content != "Hello there" {
		t.Fatalf("messages: %+v", ms)
	}
	if a.runner.Running(s.ID) {
		t.Fatal("still marked running")
	}
}

func TestStopAllKillsProcessGroup(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv("KHINETIC_TEST_PIDFILE", pidFile)
	fakeClaude(t, `head -n 1 >/dev/null
sleep 60 &
echo $! > "$KHINETIC_TEST_PIDFILE"
echo '{"type":"system","session_id":"fake-2"}'
wait
`)
	a := newTestApp(t)
	p := mustProject(t, a.store, "P")
	s, _ := a.store.CreateSession(p.ID, "New chat", "helper", nil)
	errc := make(chan error, 1)
	go func() { errc <- a.runner.Run(context.Background(), s, "work", func(string, any) {}) }()

	var child int
	waitFor(t, "child pid", func() bool {
		raw, err := os.ReadFile(pidFile)
		if err != nil {
			return false
		}
		child, err = strconv.Atoi(strings.TrimSpace(string(raw)))
		return err == nil && child > 0
	})
	waitFor(t, "running", func() bool { return a.runner.Running(s.ID) })

	a.runner.StopAll()
	select {
	case err := <-errc:
		if err == nil || err.Error() != "stopped" {
			t.Fatalf("run error: %v", err)
		}
	case <-time.After(8 * time.Second):
		t.Fatal("run did not end after StopAll")
	}
	waitFor(t, "child exit", func() bool { return errors.Is(syscall.Kill(child, 0), syscall.ESRCH) })

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := a.runner.Wait(ctx); err != nil {
		t.Fatalf("wait: %v", err)
	}
	if err := a.runner.Run(context.Background(), s, "again", func(string, any) {}); !errors.Is(err, ErrShuttingDown) {
		t.Fatalf("run after StopAll: %v", err)
	}
	ms, _ := a.store.Messages(s.ID)
	if ms[len(ms)-1].Content != "Stopped." {
		t.Fatalf("last message: %+v", ms[len(ms)-1])
	}
}
