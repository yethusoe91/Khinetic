package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

type rpcReq struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type mcpTool struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	InputSchema map[string]any `json:"inputSchema"`
}

func obj(props map[string]any, required ...string) map[string]any {
	s := map[string]any{"type": "object", "properties": props}
	if len(required) > 0 {
		s["required"] = required
	}
	return s
}

func str(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
func num(desc string) map[string]any { return map[string]any{"type": "integer", "description": desc} }

var (
	columnEnum   = map[string]any{"type": "string", "enum": Columns}
	kindEnum     = map[string]any{"type": "string", "enum": Kinds}
	priorityEnum = map[string]any{"type": "string", "enum": Priorities}
	idList       = map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "card ids that must be done before this card starts"}
	agentEnum    = map[string]any{"type": "string", "enum": append([]string{""}, runAgents...), "description": "who runs this card; with waits_for, it starts by itself when they are all done"}
)

var mcpTools = []mcpTool{
	{"board_list", "List cards on this project's board, grouped by column (todo, doing, qa, done). Bodies are shortened and done shows only the latest cards; pass id for one card in full with its history (who moved or edited it, runs, review notes), or column for every card in that column.", obj(map[string]any{"column": columnEnum, "id": num("card id to show in full")})},
	{"board_add", "Add a card to the board. kind is task, story, or bug. priority is low, normal, high, or urgent. waits_for lists card ids that must be done first; with agent set, that agent starts the card by itself once they are all done.", obj(map[string]any{
		"title": str("short card title"), "body": str("details in markdown: acceptance criteria, repro steps, notes"),
		"kind":      kindEnum,
		"priority":  priorityEnum,
		"column":    columnEnum,
		"waits_for": idList,
		"agent":     agentEnum,
	}, "title")},
	{"board_update", "Edit a card's title, body, kind, priority, waits_for or agent. Omitted fields stay the same; waits_for [] clears the list.", obj(map[string]any{
		"id": num("card id"), "title": str(""), "body": str(""),
		"kind":      kindEnum,
		"priority":  priorityEnum,
		"waits_for": idList,
		"agent":     agentEnum,
	}, "id")},
	{"board_move", "Move a card to another column.", obj(map[string]any{"id": num("card id"), "column": columnEnum}, "id", "column")},
	{"remember", "Save a durable fact, decision or preference to memory. Set global=true for facts that apply to every project.", obj(map[string]any{
		"content": str("the fact, one or two sentences"), "tags": str("comma-separated tags"), "global": map[string]any{"type": "boolean"},
	}, "content")},
	{"recall", "Search memory (this project plus global) by keywords; best matches first.", obj(map[string]any{"query": str("keywords")})},
	{"forget", "Delete a memory by id when it is wrong or out of date.", obj(map[string]any{"id": num("memory id")}, "id")},
	{"task_run", "Start an agent working on a board card in the background. The card moves to doing; the agent moves it to qa or done when finished.", obj(map[string]any{
		"id": num("card id"), "agent": map[string]any{"type": "string", "enum": runAgents},
	}, "id", "agent")},
	{"artifact_save", "Save a page the user can open in the project's Artifacts tab: a report, test plan, release note, checklist, diagram or small interactive HTML tool. kind is markdown (default), html (a complete self-contained page; inline CSS and JS only, no external URLs) or svg. Pass id to replace an existing artifact.", obj(map[string]any{
		"title": str("short title"), "content": str("the full document"),
		"kind": map[string]any{"type": "string", "enum": ArtifactKinds}, "id": num("artifact id to update"),
	}, "title", "content")},
	{"role_propose", "Suggest a standing instruction for your own role, such as an output format, structure or step the user wants every time. The chat shows it with Add and Dismiss buttons; once added, it is part of your role in future chats. Use remember for facts, not this.", obj(map[string]any{
		"text": str("the instruction, one or two sentences, written to yourself"), "why": str("one line on what the user said that led to this"),
		"scope": map[string]any{"type": "string", "enum": []string{"project", "all"}, "description": "project (default) or all projects"},
	}, "text")},
	{"artifact_list", "List this project's artifacts.", obj(map[string]any{})},
	{"artifact_read", "Read an artifact by id. Long artifacts come in pages; pass offset to read further.", obj(map[string]any{"id": num("artifact id"), "offset": num("character offset to start from")}, "id")},
	{"board_propose", "Propose new board cards to the user. The chat shows them with checkboxes and a Create button, so they can add them in one click. Use this instead of listing proposed cards in text and asking.", obj(map[string]any{
		"note": str("one line on why these cards"),
		"cards": map[string]any{"type": "array", "items": obj(map[string]any{
			"title": str("short card title"), "body": str("details in markdown"),
			"kind": kindEnum, "priority": priorityEnum,
			"agent": map[string]any{"type": "string", "enum": runAgents, "description": "who should run it"},
			"after": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}, "description": "numbers (1-based) of earlier cards in this list that must be done first; the card then starts by itself with its agent"},
		}, "title")},
	}, "cards")},
	{"chat_rename", "Rename this chat to a short topic (under 50 characters). Use it after your first reply when the title is vague or is a pasted link.", obj(map[string]any{"title": str("new title")}, "title")},
	{"notes_add", "Add items to the user's personal checklist, the paper notepad on Home. Use it when the user asks you to note, jot down or remind them of something. One short to-do per item. Pass remind_at to get a Mac notification at that time; check the current local time with `date` first.", obj(map[string]any{
		"items":     map[string]any{"type": "array", "items": str("one to-do, up to 500 characters"), "description": "the to-dos, in order"},
		"remind_at": str("optional RFC 3339 time with the user's UTC offset, e.g. 2026-12-04T15:30:00+07:00; applies to every item"),
	}, "items")},
	{"notes_list", "Read the user's personal checklist from Home, with which items are done.", obj(map[string]any{})},
	{"task_status", "Show the agent runs started for board cards: which are working, finished or failed, and each agent's latest summary.", obj(map[string]any{})},
}

func (a *App) handleMCP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", "POST")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	pid, err := strconv.ParseInt(r.PathValue("project"), 10, 64)
	if err != nil {
		http.Error(w, "bad project", http.StatusBadRequest)
		return
	}
	var sid int64
	if v := r.PathValue("session"); v != "" {
		if sid, err = strconv.ParseInt(v, 10, 64); err != nil {
			http.Error(w, "bad session", http.StatusBadRequest)
			return
		}
	}
	var req rpcReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeRPC(w, nil, nil, &rpcErr{-32700, "parse error"})
		return
	}
	if len(req.ID) == 0 {
		w.WriteHeader(http.StatusAccepted)
		return
	}
	switch req.Method {
	case "initialize":
		var p struct {
			ProtocolVersion string `json:"protocolVersion"`
		}
		_ = json.Unmarshal(req.Params, &p)
		if p.ProtocolVersion == "" {
			p.ProtocolVersion = "2025-06-18"
		}
		writeRPC(w, req.ID, map[string]any{
			"protocolVersion": p.ProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "khinetic", "version": "0.1.0"},
		}, nil)
	case "ping":
		writeRPC(w, req.ID, map[string]any{}, nil)
	case "tools/list":
		writeRPC(w, req.ID, map[string]any{"tools": mcpTools}, nil)
	case "tools/call":
		var p struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		_ = json.Unmarshal(req.Params, &p)
		out, err := a.callTool(pid, sid, p.Name, p.Arguments)
		res := map[string]any{"content": []map[string]any{{"type": "text", "text": out}}}
		if err != nil {
			res = map[string]any{"isError": true, "content": []map[string]any{{"type": "text", "text": err.Error()}}}
		} else {
			a.events.Publish(pid)
		}
		writeRPC(w, req.ID, res, nil)
	default:
		writeRPC(w, req.ID, nil, &rpcErr{-32601, "method not found: " + req.Method})
	}
}

type rpcErr struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

func writeRPC(w http.ResponseWriter, id json.RawMessage, result any, e *rpcErr) {
	w.Header().Set("Content-Type", "application/json")
	resp := map[string]any{"jsonrpc": "2.0", "id": id}
	if e != nil {
		resp["error"] = e
	} else {
		resp["result"] = result
	}
	_ = json.NewEncoder(w).Encode(resp)
}

func argStr(m map[string]any, k string) string {
	v, _ := m[k].(string)
	return strings.TrimSpace(v)
}

func argInts(m map[string]any, k string) []int64 {
	xs, ok := m[k].([]any)
	if !ok {
		return nil
	}
	out := []int64{}
	for _, x := range xs {
		if n := argInt(map[string]any{"v": x}, "v"); n > 0 {
			out = append(out, n)
		}
	}
	return out
}

func argInt(m map[string]any, k string) int64 {
	switch v := m[k].(type) {
	case float64:
		return int64(v)
	case string:
		n, _ := strconv.ParseInt(v, 10, 64)
		return n
	}
	return 0
}

func (a *App) projectCard(pid, id int64) (Card, error) {
	c, err := a.store.Card(id)
	if err != nil || c.ProjectID != pid {
		return c, fmt.Errorf("card %d not found in this project", id)
	}
	return c, nil
}

func (a *App) chatSession(pid, sid int64) (Session, error) {
	if sid == 0 {
		return Session{}, fmt.Errorf("this tool only works inside a Khinetic chat")
	}
	s, err := a.store.Session(sid)
	if err != nil || s.ProjectID != pid {
		return Session{}, fmt.Errorf("chat %d not found in this project", sid)
	}
	return s, nil
}

func (a *App) personalChat(pid, sid int64) error {
	s, err := a.chatSession(pid, sid)
	if err != nil {
		return err
	}
	if s.CardID != nil {
		return fmt.Errorf("the user's notepad is only available in chats with the user, not in card runs")
	}
	return nil
}

func chatRef(sid int64) *int64 {
	if sid == 0 {
		return nil
	}
	return &sid
}

func (a *App) callTool(pid, sid int64, name string, args map[string]any) (string, error) {
	switch name {
	case "board_propose":
		s, err := a.chatSession(pid, sid)
		if err != nil {
			return "", err
		}
		prop, err := parseProposal(args)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(prop)
		if _, err := a.store.AddMessage(s.ID, "proposal", string(raw)); err != nil {
			return "", err
		}
		return fmt.Sprintf("Showed %d proposed cards to the user with Create buttons. Don't list them again in text; say in one line that they're ready to create, and wait for them.", len(prop.Cards)), nil
	case "role_propose":
		s, err := a.chatSession(pid, sid)
		if err != nil {
			return "", err
		}
		n, err := parseRoleNote(s.Agent, args)
		if err != nil {
			return "", err
		}
		raw, _ := json.Marshal(n)
		if _, err := a.store.AddMessage(s.ID, "role_note", string(raw)); err != nil {
			return "", err
		}
		return "Showed the suggested instruction to the user with Add and Dismiss buttons. Mention it in one line and carry on; it applies from the next chat once added.", nil
	case "notes_add":
		if err := a.personalChat(pid, sid); err != nil {
			return "", err
		}
		raw, _ := args["items"].([]any)
		if len(raw) == 0 || len(raw) > 20 {
			return "", fmt.Errorf("items must hold 1 to 20 to-dos")
		}
		var texts []string
		for _, v := range raw {
			t, ok := stickyText(fmt.Sprint(v))
			if !ok {
				return "", fmt.Errorf("each item must be 1 to %d characters and %d lines", maxStickyText, maxStickyLines)
			}
			texts = append(texts, t)
		}
		at, ok := remindTime(argStr(args, "remind_at"))
		if !ok {
			return "", fmt.Errorf("remind_at must be an RFC 3339 time within a year, such as 2026-12-04T15:30:00+07:00")
		}
		if at != "" && at <= now() {
			return "", fmt.Errorf("remind_at is in the past; check the time with date")
		}
		defer a.notesChanged()
		for i, t := range texts {
			if _, err := a.store.AddSticky(t, at); err != nil {
				return "", fmt.Errorf("added %d of %d: %w", i, len(texts), err)
			}
		}
		if at != "" {
			return fmt.Sprintf("Added %d item(s) to the user's notepad on Home, with a reminder at %s.", len(texts), at), nil
		}
		return fmt.Sprintf("Added %d item(s) to the user's notepad on Home.", len(texts)), nil
	case "notes_list":
		if err := a.personalChat(pid, sid); err != nil {
			return "", err
		}
		xs, err := a.store.Sticky()
		if err != nil {
			return "", err
		}
		if len(xs) == 0 {
			return "The notepad is empty.", nil
		}
		var b strings.Builder
		for _, x := range xs {
			mark := " "
			if x.Done {
				mark = "x"
			}
			when := ""
			if x.RemindAt != "" && !x.Reminded {
				when = " (reminder " + x.RemindAt + ")"
			}
			fmt.Fprintf(&b, "- [%s] %s%s\n", mark, strings.ReplaceAll(x.Text, "\n", "\n      "), when)
		}
		return b.String(), nil
	case "chat_rename":
		s, err := a.chatSession(pid, sid)
		if err != nil {
			return "", err
		}
		t := strings.Join(strings.Fields(argStr(args, "title")), " ")
		if t == "" || len([]rune(t)) > 60 {
			return "", fmt.Errorf("title must be 1 to 60 characters")
		}
		if err := a.store.UpdateSession(s.ID, t, ""); err != nil {
			return "", err
		}
		return "Renamed this chat to " + strconv.Quote(t) + ".", nil
	case "board_list":
		cards, err := a.store.Cards(pid)
		if err != nil {
			return "", err
		}
		id := argInt(args, "id")
		out := boardText(cards, argStr(args, "column"), id)
		if slices.ContainsFunc(cards, func(c Card) bool { return c.ID == id }) {
			out = strings.TrimRight(out, "\n") + a.store.historyText(id)
		}
		return out, nil
	case "board_add":
		title := argStr(args, "title")
		if title == "" {
			return "", fmt.Errorf("title is required")
		}
		c, err := a.store.SaveCard(Card{ProjectID: pid, Title: title, Body: argStr(args, "body"),
			Kind: argStr(args, "kind"), Priority: argStr(args, "priority"), Column: argStr(args, "column"),
			WaitsFor: argInts(args, "waits_for"), RunAgent: argStr(args, "agent"), By: a.mcpActor(sid), FromChat: chatRef(sid)})
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Added card #%d to %s.%s", c.ID, c.Column, depsText(c)), nil
	case "board_update":
		c, err := a.projectCard(pid, argInt(args, "id"))
		if err != nil {
			return "", err
		}
		for k, dst := range map[string]*string{"title": &c.Title, "body": &c.Body, "kind": &c.Kind, "priority": &c.Priority, "agent": &c.RunAgent} {
			if _, ok := args[k]; ok {
				*dst = argStr(args, k)
			}
		}
		if _, ok := args["waits_for"]; ok {
			c.WaitsFor = argInts(args, "waits_for")
			if c.WaitsFor == nil {
				c.WaitsFor = []int64{}
			}
		}
		c.By = a.mcpActor(sid)
		if c, err = a.store.SaveCard(c); err != nil {
			return "", err
		}
		return fmt.Sprintf("Updated card #%d.%s", c.ID, depsText(c)), nil
	case "board_move":
		c, err := a.projectCard(pid, argInt(args, "id"))
		if err != nil {
			return "", err
		}
		c, err = a.store.MoveCardBy(c.ID, argStr(args, "column"), -1, a.mcpActor(sid))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Moved card #%d to %s.", c.ID, c.Column), nil
	case "remember":
		content := argStr(args, "content")
		if content == "" {
			return "", fmt.Errorf("content is required")
		}
		var scope *int64
		if g, _ := args["global"].(bool); !g {
			scope = &pid
		}
		m, err := a.store.AddMemory(scope, content, argStr(args, "tags"))
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Saved memory #%d.", m.ID), nil
	case "recall":
		mems, err := a.store.Memories(pid, "")
		if err != nil {
			return "", err
		}
		return recallText(mems, argStr(args, "query")), nil
	case "forget":
		id := argInt(args, "id")
		mems, _ := a.store.Memories(pid, "")
		for _, m := range mems {
			if m.ID == id {
				return fmt.Sprintf("Forgot memory #%d.", id), a.store.DeleteMemory(id)
			}
		}
		return "", fmt.Errorf("memory %d not found", id)
	case "task_run":
		c, err := a.projectCard(pid, argInt(args, "id"))
		if err != nil {
			return "", err
		}
		agent := argStr(args, "agent")
		if agent == "lead" || agent == "" {
			agent = "helper"
		}
		if c.Blocked {
			return "", fmt.Errorf("card #%d%s that are not done yet. Set agent on it with board_update and it starts by itself when they are done", c.ID, depsText(c))
		}
		sess, err := a.startTaskFrom(c, agent, sid)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Started %s on card #%d in chat %d.", persona(agent).Name, c.ID, sess.ID), nil
	case "artifact_save":
		x := Artifact{ID: argInt(args, "id"), ProjectID: pid, Title: argStr(args, "title"), Kind: argStr(args, "kind"), Content: argStr(args, "content")}
		if sid != 0 {
			x.SessionID = &sid
		}
		x, err := a.store.SaveArtifact(x)
		if err != nil {
			return "", err
		}
		a.events.Publish(pid)
		return fmt.Sprintf("Saved artifact #%d %q (%s). The user can open it in the Artifacts tab.", x.ID, x.Title, x.Kind), nil
	case "artifact_list":
		xs, err := a.store.Artifacts(pid)
		if err != nil {
			return "", err
		}
		if len(xs) == 0 {
			return "No artifacts yet.", nil
		}
		var b strings.Builder
		for i, x := range xs {
			if i == artifactLimit {
				fmt.Fprintf(&b, "(%d older artifacts not shown)\n", len(xs)-i)
				break
			}
			fmt.Fprintf(&b, "- #%d %s (%s, %d bytes, updated %s)\n", x.ID, x.Title, x.Kind, x.Size, x.UpdatedAt)
		}
		return b.String(), nil
	case "artifact_read":
		x, err := a.store.Artifact(argInt(args, "id"))
		if err != nil || x.ProjectID != pid {
			return "", fmt.Errorf("artifact %d not found", argInt(args, "id"))
		}
		return pageText(fmt.Sprintf("#%d %s (%s)", x.ID, x.Title, x.Kind), x.Content, argInt(args, "offset")), nil
	case "task_status":
		ss, err := a.store.Sessions(pid)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		pick := map[int64]int64{}
		for _, x := range ss {
			if x.CardID == nil {
				continue
			}
			if cur, ok := pick[*x.CardID]; !ok || a.runner.Running(x.ID) && !a.runner.Running(cur) {
				pick[*x.CardID] = x.ID
			}
		}
		shown, older := 0, 0
		for _, x := range ss {
			if x.CardID == nil || pick[*x.CardID] != x.ID {
				continue
			}
			if shown >= taskStatusLimit && !a.runner.Running(x.ID) {
				older++
				continue
			}
			shown++
			state := "finished"
			if a.runner.Running(x.ID) {
				state = "working"
			}
			col := "deleted"
			if c, err := a.store.Card(*x.CardID); err == nil {
				col = c.Column
			}
			if state != "working" {
				switch a.store.LastRunStatus(x.ID) {
				case RunError:
					state = "failed"
				case RunStopped:
					state = "stopped"
				}
			}
			fmt.Fprintf(&b, "- card #%d (%s) · %s · %s\n", *x.CardID, col, persona(x.Agent).Name, state)
			if last := a.store.LastAssistant(x.ID); last != "" && state != "working" {
				fmt.Fprintf(&b, "  last summary: %s\n", tailRunes(strings.Join(strings.Fields(last), " "), 300))
			}
		}
		if older > 0 {
			fmt.Fprintf(&b, "(%d older tasks not shown)\n", older)
		}
		if b.Len() == 0 {
			return "No tasks have been started yet.", nil
		}
		return b.String(), nil
	}
	return "", fmt.Errorf("unknown tool %s", name)
}
