package main

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

const (
	maxShotBytes   = 5 << 20
	maxShotsPerUse = 4
)

type ToolMeta struct {
	Say        string   `json:"say,omitempty"`
	Steps      []string `json:"steps,omitempty"`
	StepStates []string `json:"step_states,omitempty"`
	State      string   `json:"state,omitempty"`
	Err        string   `json:"err,omitempty"`
	Ms         int64    `json:"ms,omitempty"`
	URL        string   `json:"url,omitempty"`
}

type toolCall struct {
	msgID  int64
	name   string
	input  json.RawMessage
	start  time.Time
	meta   ToolMeta
	chrome bool
}

type toolResult struct {
	Type      string          `json:"type"`
	ToolUseID string          `json:"tool_use_id"`
	IsError   bool            `json:"is_error"`
	Content   json.RawMessage `json:"content"`
}

type resultBlock struct {
	Type   string `json:"type"`
	Text   string `json:"text"`
	Source struct {
		Type      string `json:"type"`
		MediaType string `json:"media_type"`
		Data      string `json:"data"`
	} `json:"source"`
}

const devtoolsPrefix = "mcp__chrome-devtools__"

// chromeTool reports whether name is a browser tool, from the Claude in
// Chrome extension (subscription runs) or chrome-devtools-mcp (API-key runs).
func chromeTool(name string) (string, bool) {
	if short, ok := strings.CutPrefix(name, "mcp__claude-in-chrome__"); ok {
		return short, true
	}
	return strings.CutPrefix(name, devtoolsPrefix)
}

func toolMeta(name string, input json.RawMessage) ToolMeta {
	short, ok := chromeTool(name)
	if !ok {
		return ToolMeta{}
	}
	if strings.HasPrefix(name, devtoolsPrefix) {
		return ToolMeta{Say: devtoolsSay(short, input)}
	}
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	if short == "browser_batch" {
		steps := []string{}
		list, _ := m["actions"].([]any)
		for _, x := range list {
			a, _ := x.(map[string]any)
			n, _ := a["name"].(string)
			in, _ := json.Marshal(a["input"])
			steps = append(steps, chromeSay(n, in))
		}
		return ToolMeta{Steps: steps}
	}
	return ToolMeta{Say: chromeSay(short, input)}
}

func chromeSay(short string, input json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	str := func(k string) string { v, _ := m[k].(string); return v }
	if s := str("action_summary"); s != "" {
		return clip(s, 140)
	}
	switch short {
	case "computer":
		switch a := str("action"); a {
		case "left_click", "right_click", "double_click", "triple_click":
			return "Clicked"
		case "type":
			return fmt.Sprintf("Typed “%s”", clip(str("text"), 60))
		case "key":
			return "Pressed " + clip(str("text"), 40)
		case "screenshot":
			return "Took a screenshot"
		case "scroll", "scroll_to":
			if d := str("scroll_direction"); d != "" {
				return "Scrolled " + d
			}
			return "Scrolled"
		case "wait":
			if d, ok := m["duration"].(float64); ok {
				return fmt.Sprintf("Waited %gs", d)
			}
			return "Waited"
		case "hover":
			return "Hovered"
		case "zoom":
			return "Zoomed in"
		case "left_click_drag":
			return "Dragged"
		default:
			return strings.ReplaceAll(a, "_", " ")
		}
	case "navigate":
		if u := str("url"); u == "back" || u == "forward" {
			return "Went " + u
		} else if u != "" {
			return "Opened " + clip(u, 120)
		}
	case "find":
		return fmt.Sprintf("Looked for “%s”", clip(str("query"), 80))
	case "form_input":
		if v, ok := m["value"]; ok {
			return fmt.Sprintf("Set a field to “%s”", clip(fmt.Sprint(v), 60))
		}
		return "Filled a field"
	case "javascript_tool":
		return "Ran a script"
	case "read_page", "get_page_text":
		return "Read the page"
	case "upload_image", "file_upload":
		return "Uploaded a file"
	case "read_console_messages":
		return "Read the console"
	case "read_network_requests":
		return "Read network requests"
	case "select_browser":
		if id := str("deviceId"); id != "" {
			return "Used browser " + clip(id, browserHintIDChars)
		}
		return "Chose a browser"
	case "list_connected_browsers":
		return "Checked the connected browsers"
	case "switch_browser":
		return "Asked you to pick a browser in Chrome"
	}
	if strings.HasPrefix(short, "tabs_") {
		return ""
	}
	return strings.ReplaceAll(short, "_", " ")
}

// devtoolsSay turns a chrome-devtools-mcp call into a short readable step.
func devtoolsSay(short string, input json.RawMessage) string {
	var m map[string]any
	_ = json.Unmarshal(input, &m)
	str := func(k string) string { v, _ := m[k].(string); return v }
	switch short {
	case "click", "click_at":
		if d, _ := m["dblClick"].(bool); d {
			return "Double-clicked"
		}
		return "Clicked"
	case "hover":
		return "Hovered"
	case "drag":
		return "Dragged"
	case "fill":
		return fmt.Sprintf("Set a field to “%s”", clip(str("value"), 60))
	case "fill_form":
		if list, _ := m["elements"].([]any); len(list) > 1 {
			return fmt.Sprintf("Filled %d fields", len(list))
		}
		return "Filled a field"
	case "type_text":
		return fmt.Sprintf("Typed “%s”", clip(str("text"), 60))
	case "press_key":
		return "Pressed " + clip(str("key"), 40)
	case "upload_file":
		return "Uploaded a file"
	case "handle_dialog":
		if str("action") == "dismiss" {
			return "Dismissed a dialog"
		}
		return "Accepted a dialog"
	case "navigate_page":
		switch t := str("type"); t {
		case "back", "forward":
			return "Went " + t
		case "reload":
			return "Reloaded the page"
		}
		if u := str("url"); u != "" {
			return "Opened " + clip(u, 120)
		}
	case "new_page":
		if u := str("url"); u != "" {
			return "Opened " + clip(u, 120) + " in a new tab"
		}
	case "close_page":
		return "Closed a tab"
	case "list_pages", "select_page":
		return ""
	case "take_screenshot":
		return "Took a screenshot"
	case "take_snapshot":
		return "Read the page"
	case "evaluate_script":
		return "Ran a script"
	case "wait_for":
		if t := str("text"); t != "" {
			return fmt.Sprintf("Waited for “%s”", clip(t, 60))
		}
		return "Waited"
	case "list_console_messages", "get_console_message":
		return "Read the console"
	case "list_network_requests", "get_network_request":
		return "Read network requests"
	case "resize_page":
		return "Resized the page"
	}
	return strings.ReplaceAll(short, "_", " ")
}

func parseResults(raw json.RawMessage) []toolResult {
	var blocks []toolResult
	if json.Unmarshal(raw, &blocks) != nil {
		return nil
	}
	out := blocks[:0]
	for _, b := range blocks {
		if b.Type == "tool_result" && b.ToolUseID != "" {
			out = append(out, b)
		}
	}
	return out
}

func (t toolResult) blocks() []resultBlock {
	var s string
	if json.Unmarshal(t.Content, &s) == nil {
		return []resultBlock{{Type: "text", Text: s}}
	}
	var bs []resultBlock
	_ = json.Unmarshal(t.Content, &bs)
	return bs
}

func (t toolResult) errText() string {
	for _, b := range t.blocks() {
		if b.Type == "text" && strings.TrimSpace(b.Text) != "" {
			return clip(b.Text, 240)
		}
	}
	return "The action failed."
}

func (t toolResult) images() [][2]string {
	out := [][2]string{}
	for _, b := range t.blocks() {
		if b.Type == "image" && b.Source.Type == "base64" && inlineImages[b.Source.MediaType] {
			out = append(out, [2]string{b.Source.MediaType, b.Source.Data})
		}
	}
	return out
}

func (t toolResult) text() string {
	var b strings.Builder
	for _, x := range t.blocks() {
		if x.Type == "text" {
			b.WriteString(x.Text)
			b.WriteString("\n")
		}
	}
	return b.String()
}

var (
	tabLine   = regexp.MustCompile(`tabId (\d+): ".*" \("([^"]+)"\)\s*$`)
	ranOnTab  = regexp.MustCompile(`Executed on tabId: (\d+)`)
	batchLine = regexp.MustCompile(`^\[([^\]]+)\] (.*)$`)
	stopAt    = regexp.MustCompile(`Stopped before actions\[(\d+)\]`)
)

func noMatch(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), "0 elements")
}

func tabURL(text string) string {
	ran := ""
	if m := ranOnTab.FindStringSubmatch(text); m != nil {
		ran = m[1]
	}
	urls := map[string]string{}
	order := []string{}
	for _, line := range strings.Split(text, "\n") {
		if m := tabLine.FindStringSubmatch(line); m != nil {
			urls[m[1]] = m[2]
			order = append(order, m[1])
		}
	}
	u := urls[ran]
	if ran == "" && len(order) == 1 {
		u = urls[order[0]]
	}
	if webURL(u) {
		return u
	}
	return ""
}

func judge(meta *ToolMeta, short, text string) {
	if meta.Steps == nil {
		if short == "find" && noMatch(text) {
			meta.State, meta.Err = "warn", "Nothing on the page matched."
		}
		return
	}
	states := make([]string, len(meta.Steps))
	k := 0
	stop := -1
	for _, line := range strings.Split(text, "\n") {
		m := batchLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		if m[1] == "browser_batch" {
			if st := stopAt.FindStringSubmatch(m[2]); st != nil {
				fmt.Sscan(st[1], &stop)
				reason := m[2]
				if _, after, ok := strings.Cut(reason, "): "); ok {
					reason = after
				}
				reason, _, _ = strings.Cut(reason, ". ")
				meta.Err = clip("Stopped early: "+strings.TrimSuffix(reason, ".")+".", 200)
			}
			continue
		}
		if k < len(states) {
			switch {
			case strings.HasPrefix(m[2], "Error"):
				states[k] = "err"
			case strings.HasPrefix(m[1], "find") && noMatch(m[2]):
				states[k] = "warn"
			default:
				states[k] = "ok"
			}
		}
		k++
	}
	if stop >= 0 {
		for i := stop; i < len(states); i++ {
			states[i] = "skip"
		}
	}
	meta.StepStates = states
	if meta.State != "err" {
		for _, st := range states {
			if st == "err" {
				meta.State = "err"
				break
			}
			if st == "warn" || st == "skip" {
				meta.State = "warn"
			}
		}
	}
	if meta.State == "warn" && meta.Err == "" {
		meta.Err = "Nothing on the page matched."
	}
}

func (r *Runner) finishTool(s Session, c toolCall, res toolResult) (ToolMeta, []Attachment) {
	meta := c.meta
	meta.State, meta.Ms = "ok", time.Since(c.start).Milliseconds()
	if res.IsError {
		meta.State, meta.Err = "err", res.errText()
	}
	r.noteBrowser(c, res)
	if short, ok := chromeTool(c.name); ok {
		text := res.text()
		meta.URL = tabURL(text)
		if !res.IsError {
			judge(&meta, short, text)
		}
	}
	if b, err := json.Marshal(meta); err == nil {
		_ = r.store.SetMessageMeta(c.msgID, string(b))
	}
	if !c.chrome {
		return meta, nil
	}
	shots := []Attachment{}
	for i, img := range res.images() {
		if i >= maxShotsPerUse {
			break
		}
		if x, ok := r.saveShot(s, c.msgID, i, img[0], img[1]); ok {
			shots = append(shots, x)
		}
	}
	if len(shots) > 0 {
		_ = r.store.LinkAttachments(c.msgID, shots)
	}
	return meta, shots
}

func (r *Runner) saveShot(s Session, msgID int64, i int, mimeType, data string) (Attachment, bool) {
	if base64.StdEncoding.DecodedLen(len(data)) > maxShotBytes {
		return Attachment{}, false
	}
	b, err := base64.StdEncoding.DecodeString(data)
	if err != nil {
		return Attachment{}, false
	}
	ext := map[string]string{"image/png": ".png", "image/jpeg": ".jpg", "image/gif": ".gif", "image/webp": ".webp"}[mimeType]
	dir := attachDir(r.dataDir, s.ProjectID, s.ID)
	if os.MkdirAll(dir, 0o700) != nil {
		return Attachment{}, false
	}
	name := fmt.Sprintf("screenshot-%d-%d%s", msgID, i+1, ext)
	path := filepath.Join(dir, name)
	if os.WriteFile(path, b, 0o600) != nil {
		return Attachment{}, false
	}
	x, err := r.store.AddAttachment(Attachment{SessionID: s.ID, Name: name, Mime: mimeType, Size: int64(len(b)), Path: path})
	if err != nil {
		_ = os.Remove(path)
		return Attachment{}, false
	}
	return x, true
}
