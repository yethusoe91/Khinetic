package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

const (
	maxCardRefs  = 5
	maxRefChecks = 20
)

var cardRef = regexp.MustCompile(`(?:^|\s)#(\d{1,9})\b`)

func (a *App) cardContext(projectID int64, text string) string {
	var seen []int64
	var b strings.Builder
	for _, m := range cardRef.FindAllStringSubmatch(text, maxRefChecks) {
		id, _ := strconv.ParseInt(m[1], 10, 64)
		if slices.Contains(seen, id) {
			continue
		}
		if len(seen) >= maxCardRefs {
			break
		}
		c, err := a.store.Card(id)
		if err != nil || c.ProjectID != projectID {
			continue
		}
		seen = append(seen, id)
		fmt.Fprintf(&b, "\n\n#%d %s (%s, %s, %s priority)", c.ID, c.Title, c.Column, c.Kind, c.Priority)
		if body := strings.TrimSpace(c.Body); body != "" {
			if r := []rune(body); len(r) > 1500 {
				body = string(r[:1500]) + "…"
			}
			b.WriteString("\n" + body)
		}
	}
	if b.Len() == 0 {
		return ""
	}
	return "\n\nCards mentioned in this message:" + b.String()
}
