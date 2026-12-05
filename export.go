package main

import (
	"fmt"
	"mime"
	"net/http"
	"strings"
)

func fileSlug(title, fallback string) string {
	name := strings.Trim(strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' {
			return c
		}
		return '-'
	}, title), "-")
	for strings.Contains(name, "--") {
		name = strings.ReplaceAll(name, "--", "-")
	}
	if name == "" {
		return fallback
	}
	return name
}

func chatMarkdown(title, agent string, msgs []Message) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)
	first := true
	for _, m := range msgs {
		if (m.Role != "user" && m.Role != "assistant") || strings.TrimSpace(m.Content) == "" {
			continue
		}
		if !first {
			b.WriteString("\n\n---\n\n")
		}
		first = false
		who := "You"
		if m.Role == "assistant" {
			who = personaName(agent)
		}
		fmt.Fprintf(&b, "**%s:**\n\n%s", who, strings.TrimSpace(m.Content))
	}
	b.WriteString("\n")
	return b.String()
}

func (a *App) exportRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/sessions/{id}/markdown", func(w http.ResponseWriter, r *http.Request) {
		id, _ := pathID(r, "id")
		s, err := a.store.Session(id)
		if err != nil {
			fail(w, err)
			return
		}
		msgs, err := a.store.Messages(id)
		if err != nil {
			fail(w, err)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "text/markdown; charset=utf-8")
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fileSlug(s.Title, "chat") + ".md"}))
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(chatMarkdown(s.Title, s.Agent, msgs)))
	})
}
