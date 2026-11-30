package main

import (
	"fmt"
	"sort"
	"strings"
)

const (
	boardBodyLimit  = 300
	boardDoneLimit  = 10
	boardOpenLimit  = 25
	artifactLimit   = 30
	recallLimit     = 20
	recallItemLimit = 500
	pageLimit       = 12000
	taskStatusLimit = 15
)

func headRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func tailRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return "…" + string(r[len(r)-n:])
}

func boardText(cards []Card, col string, id int64) string {
	var b strings.Builder
	if id != 0 {
		for _, x := range cards {
			if x.ID == id {
				fmt.Fprintf(&b, "#%d [%s/%s] in %s: %s%s%s\n\n%s\n", x.ID, x.Kind, x.Priority, x.Column, x.Title, depsText(x), runText(x), x.Body)
				return b.String()
			}
		}
		return fmt.Sprintf("Card #%d is not on this board.", id)
	}
	for _, c := range Columns {
		if col != "" && c != col {
			continue
		}
		var in []Card
		for _, x := range cards {
			if x.Column == c {
				in = append(in, x)
			}
		}
		fmt.Fprintf(&b, "## %s (%d)\n", c, len(in))
		if len(in) == 0 {
			b.WriteString("(empty)\n")
			continue
		}
		if c == "done" && col == "" {
			sort.Slice(in, func(i, j int) bool { return in[i].UpdatedAt > in[j].UpdatedAt })
			for i, x := range in {
				if i == boardDoneLimit {
					fmt.Fprintf(&b, "(%d older done cards; pass column=done to list them)\n", len(in)-i)
					break
				}
				fmt.Fprintf(&b, "- #%d [%s] %s\n", x.ID, x.Kind, x.Title)
			}
			continue
		}
		for i, x := range in {
			if i == boardOpenLimit && col == "" {
				fmt.Fprintf(&b, "(%d more; pass column=%s to list them)\n", len(in)-i, c)
				break
			}
			fmt.Fprintf(&b, "- #%d [%s/%s] %s%s%s\n", x.ID, x.Kind, x.Priority, x.Title, depsText(x), runText(x))
			if body := strings.Join(strings.Fields(x.Body), " "); body != "" {
				fmt.Fprintf(&b, "  %s\n", headRunes(body, boardBodyLimit))
			}
		}
	}
	return b.String()
}

func recallText(mems []Memory, query string) string {
	words := strings.Fields(strings.ToLower(query))
	type hit struct {
		m     Memory
		score int
	}
	var hits []hit
	for _, m := range mems {
		text := strings.ToLower(m.Content + " " + m.Tags)
		n := 0
		for _, w := range words {
			if strings.Contains(text, w) {
				n++
			}
		}
		if n > 0 || len(words) == 0 {
			hits = append(hits, hit{m, n})
		}
	}
	if len(hits) == 0 {
		return "No matching memories."
	}
	sort.SliceStable(hits, func(i, j int) bool { return hits[i].score > hits[j].score })
	var b strings.Builder
	for i, h := range hits {
		if i == recallLimit {
			fmt.Fprintf(&b, "(%d more matches; use more specific keywords)\n", len(hits)-i)
			break
		}
		scope := "project"
		if h.m.ProjectID == nil {
			scope = "global"
		}
		fmt.Fprintf(&b, "- #%d [%s] %s", h.m.ID, scope, headRunes(strings.Join(strings.Fields(h.m.Content), " "), recallItemLimit))
		if h.m.Tags != "" {
			fmt.Fprintf(&b, " (tags: %s)", h.m.Tags)
		}
		b.WriteString("\n")
	}
	return b.String()
}

func pageText(head, content string, offset int64) string {
	r := []rune(content)
	total := int64(len(r))
	if offset < 0 || offset > total {
		offset = 0
	}
	end := min(offset+pageLimit, total)
	out := head + "\n\n" + string(r[offset:end])
	if end < total {
		out += fmt.Sprintf("\n\n(showing characters %d to %d of %d; call again with offset %d for more)", offset, end, total, end)
	}
	return out
}
