package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
)

type ProposedCard struct {
	Title    string `json:"title"`
	Body     string `json:"body,omitempty"`
	Kind     string `json:"kind"`
	Priority string `json:"priority"`
	Agent    string `json:"agent,omitempty"`
	After    []int  `json:"after,omitempty"`
	CardID   int64  `json:"card_id,omitempty"`
}

type Proposal struct {
	Note  string         `json:"note,omitempty"`
	Cards []ProposedCard `json:"cards"`
}

func parseProposal(args map[string]any) (Proposal, error) {
	raw, _ := json.Marshal(args)
	var p Proposal
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("cards must be a list of {title, body, kind, priority, agent, after}")
	}
	if len(p.Cards) == 0 || len(p.Cards) > 20 {
		return p, fmt.Errorf("propose 1 to 20 cards")
	}
	for i := range p.Cards {
		c := &p.Cards[i]
		c.Title = strings.TrimSpace(c.Title)
		c.CardID = 0
		if c.Title == "" {
			return p, fmt.Errorf("card %d has no title", i+1)
		}
		if !slices.Contains(Kinds, c.Kind) {
			c.Kind = "task"
		}
		if !slices.Contains(Priorities, c.Priority) {
			c.Priority = "normal"
		}
		if !slices.Contains(runAgents, c.Agent) {
			c.Agent = ""
		}
		for _, n := range c.After {
			if n < 1 || n > i {
				return p, fmt.Errorf("card %d: after lists card numbers that come before it in this list (1 to %d)", i+1, i)
			}
		}
	}
	return p, nil
}

func (a *App) acceptProposal(w http.ResponseWriter, r *http.Request) {
	sid, _ := pathID(r, "id")
	mid, _ := pathID(r, "msg")
	var in struct {
		Pick []int `json:"pick"`
	}
	if err := decode(r, &in); err != nil || len(in.Pick) == 0 {
		badBody(w, err, "pick at least one card")
		return
	}
	s, err := a.store.Session(sid)
	if err != nil {
		fail(w, err)
		return
	}
	m, err := a.store.Message(mid)
	if err != nil || m.SessionID != sid || m.Role != "proposal" {
		fail(w, ErrNotFound)
		return
	}
	var p Proposal
	if err := json.Unmarshal([]byte(m.Content), &p); err != nil {
		fail(w, errors.New("broken proposal"))
		return
	}
	made := []Card{}
	slices.Sort(in.Pick)
	for _, i := range in.Pick {
		if i < 0 || i >= len(p.Cards) || p.Cards[i].CardID != 0 {
			continue
		}
		pc := p.Cards[i]
		var deps []int64
		for _, n := range pc.After {
			if n < 1 || n > i {
				continue
			}
			if id := p.Cards[n-1].CardID; id != 0 {
				if d, err := a.store.Card(id); err == nil && d.ProjectID == s.ProjectID {
					deps = append(deps, id)
				}
			}
		}
		c, err := a.store.SaveCard(Card{ProjectID: s.ProjectID, Title: pc.Title, Body: pc.Body, Kind: pc.Kind, Priority: pc.Priority, Column: "todo", RunAgent: pc.Agent, WaitsFor: deps, By: "you", FromChat: &sid})
		if err != nil {
			fail(w, err)
			return
		}
		p.Cards[i].CardID = c.ID
		made = append(made, c)
	}
	raw, _ := json.Marshal(p)
	if err := a.store.UpdateMessage(mid, string(raw)); err != nil {
		fail(w, err)
		return
	}
	a.events.Publish(s.ProjectID)
	writeJSON(w, map[string]any{"created": made, "proposal": p})
}
