package main

import (
	"net/http"
	"os"
	"slices"
	"strings"
	"testing"
)

func TestAPIKeyRoundTrip(t *testing.T) {
	a := newTestApp(t)
	h := a.routes()
	key := "sk-ant-api03-" + strings.Repeat("x", 30) + "abcd"

	var st struct {
		Set  bool   `json:"set"`
		Hint string `json:"hint"`
	}
	do(t, h, "GET", "/api/api-key", nil).json(t, &st)
	if st.Set {
		t.Fatal("key set before saving")
	}

	if r := do(t, h, "PUT", "/api/api-key", map[string]string{"key": "nope"}); r.Code != http.StatusBadRequest {
		t.Fatalf("bad key: got %d", r.Code)
	}

	r := do(t, h, "PUT", "/api/api-key", map[string]string{"key": "  " + key + "\n"})
	if r.Code != http.StatusOK {
		t.Fatalf("save: %d %s", r.Code, r.Body)
	}
	r.json(t, &st)
	if !st.Set || st.Hint != "sk-ant-…abcd" || strings.Contains(string(r.Body), key) {
		t.Fatalf("status leaks or wrong: %s", r.Body)
	}
	fi, err := os.Stat(apiKeyPath(a.runner.dataDir))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("key file: %v %v", fi, err)
	}
	if !slices.Contains(claudeEnv(loadAPIKey(a.runner.dataDir)), "ANTHROPIC_API_KEY="+key) {
		t.Fatal("key not passed to claude")
	}

	do(t, h, "DELETE", "/api/api-key", nil).json(t, &st)
	if st.Set || loadAPIKey(a.runner.dataDir) != "" {
		t.Fatal("key not removed")
	}
}

func TestClaudeEnvDropsInheritedKey(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-ant-from-shell")
	for _, kv := range claudeEnv("") {
		if strings.HasPrefix(kv, "ANTHROPIC_API_KEY=") {
			t.Fatal("inherited key leaked into claude env")
		}
	}
}
