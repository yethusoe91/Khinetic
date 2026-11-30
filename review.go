package main

import (
	"fmt"
	"net/http"
	"strings"
)

type ReviewResult struct {
	Card      Card   `json:"card"`
	SessionID *int64 `json:"session_id,omitempty"`
}

func reviewPrompt(c Card, note string) string {
	return fmt.Sprintf("The user reviewed card #%d (%s) and sent it back.\n\nReview note:\n%s\n\nFix this now, without waiting for confirmation. When you finish, move card #%d with board_move to \"qa\" again for another review, or leave it in \"doing\" and say exactly what you need if you are blocked. End with a short summary of what changed.", c.ID, c.Title, note, c.ID)
}

func (a *App) latestCardSession(c Card) (Session, bool) {
	ss, err := a.store.Sessions(c.ProjectID)
	if err != nil {
		return Session{}, false
	}
	var best Session
	found := false
	for _, s := range ss {
		if s.CardID != nil && *s.CardID == c.ID && (!found || s.ID > best.ID) {
			best, found = s, true
		}
	}
	return best, found
}

func (a *App) reviewCard(w http.ResponseWriter, r *http.Request) {
	id, _ := pathID(r, "id")
	c, err := a.store.Card(id)
	if err != nil {
		fail(w, err)
		return
	}
	var in struct {
		Action string `json:"action"`
		Note   string `json:"note"`
	}
	if err := decode(r, &in); err != nil {
		badBody(w, err, "invalid JSON body")
		return
	}
	in.Note = strings.TrimSpace(in.Note)
	switch in.Action {
	case "approve":
		c, err = a.store.MoveCard(c.ID, "done", 0)
		if err != nil {
			fail(w, err)
			return
		}
		a.store.LogCard(c.ID, "approved", "you", "")
		a.events.Publish(c.ProjectID)
		writeJSON(w, ReviewResult{Card: c})
	case "back":
		if in.Note == "" {
			bad(w, "say what needs fixing")
			return
		}
		s, ok := a.latestCardSession(c)
		if !ok {
			c.Body = strings.TrimSpace(c.Body + "\n\n**Review note:** " + in.Note)
			if c, err = a.store.SaveCard(c); err == nil {
				c, err = a.store.MoveCard(c.ID, "todo", 0)
			}
			if err != nil {
				fail(w, err)
				return
			}
			a.store.LogCard(c.ID, "sent_back", "you", in.Note)
			a.events.Publish(c.ProjectID)
			writeJSON(w, ReviewResult{Card: c})
			return
		}
		if a.runner.Running(s.ID) {
			fail(w, ErrCardBusy)
			return
		}
		prev := c.Column
		if c, err = a.store.MoveCard(c.ID, "doing", 0); err != nil {
			fail(w, err)
			return
		}
		err = a.runner.Background(s, reviewPrompt(c, in.Note), func(err error) {
			if err != nil {
				_, _ = a.store.AddMessage(s.ID, "error", err.Error())
			}
			a.events.Publish(c.ProjectID)
		})
		if err != nil {
			_, _ = a.store.MoveCard(c.ID, prev, 0)
			fail(w, err)
			return
		}
		a.store.LogCard(c.ID, "sent_back", "you", in.Note)
		a.events.Publish(c.ProjectID)
		sid := s.ID
		writeJSON(w, ReviewResult{Card: c, SessionID: &sid})
	default:
		bad(w, "action must be approve or back")
	}
}
