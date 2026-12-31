package pigdsh

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

const (
	dshLinkCustomType    = "dsh-session-link"
	maxSessionScanFiles  = 60
	maxPublishedSessions = 40
	maxSessionLineBytes  = 4 * 1024 * 1024
)

// DSHHeaderLine models DeepSeek Harness session format v4 HeaderLine.
type DSHHeaderLine struct {
	Type            string `json:"type"` // "session"
	Version         int    `json:"version"`
	ID              string `json:"id"`
	CreatedAt       int64  `json:"createdAt"`
	Cwd             string `json:"cwd,omitempty"`
	ParentSession   string `json:"parentSession,omitempty"`
	IsSeeded        bool   `json:"isSeeded"`
	Origin          string `json:"origin,omitempty"`
	DelegationDepth int    `json:"delegationDepth"`
	AgentPreset     string `json:"agentPreset,omitempty"`
}

// DSHSessionEvent models DeepSeek Harness session format v4 SessionEvent envelope.
type DSHSessionEvent struct {
	Type      string         `json:"type"`
	Seq       int            `json:"seq"`
	Time      int64          `json:"time"`
	Data      map[string]any `json:"data"`
	SurfaceOp any            `json:"surfaceOp,omitempty"`
	Ignorable bool           `json:"ignorable,omitempty"`
}

// DSHTranscriptMessage is a normalized user/assistant message extracted from a DSH session.
type DSHTranscriptMessage struct {
	Seq     int
	Role    string
	Content string
	TimeMs  int64
}

// SessionSummary describes a discovered DSH, PiG, or linked bidirectional session.
type SessionSummary struct {
	ID           string `json:"id"`
	Source       string `json:"source"` // "dsh" | "pig" | "linked"
	Title        string `json:"title"`
	Cwd          string `json:"cwd,omitempty"`
	Origin       string `json:"origin,omitempty"` // "" | "subagent" | "side" | "rewind"
	AgentPreset  string `json:"agentPreset,omitempty"`
	Active       bool   `json:"active,omitempty"`
	UpdatedAt    string `json:"updatedAt,omitempty"`
	Path         string `json:"path,omitempty"`
	DSHPath      string `json:"dshPath,omitempty"`
	PigPath      string `json:"pigPath,omitempty"`
	MessageCount int    `json:"messageCount,omitempty"`
	LastSeq      int    `json:"lastSeq,omitempty"`
}

// LinkedSession tracks an active PiG session linked to a plaintext DSH session JSONL
// for strictly monotonic append-only write-back.
type LinkedSession struct {
	DSHID   string
	DSHPath string
	PigPath string
}

// ResolvePigAgentDir returns PIG_CODING_AGENT_DIR if set, else ~/.pig/agent.
func ResolvePigAgentDir(homeDir string) string {
	if env := strings.TrimSpace(os.Getenv("PIG_CODING_AGENT_DIR")); env != "" {
		return env
	}
	if homeDir == "" {
		homeDir, _ = os.UserHomeDir()
	}
	if homeDir == "" {
		return filepath.Join(".pig", "agent")
	}
	return filepath.Join(homeDir, ".pig", "agent")
}

// DiscoverSessions scans plaintext DSH sessions
// ($DSH_HOME/sessions/<projectKey>/<sessionId>/session.v4.jsonl and session.jsonl)
// alongside PiG v3 sessions (<pigAgentDir>/sessions/**/*.jsonl), sorted newest-first.
func DiscoverSessions(dshHome, pigAgentDir, activeSessionFile string, linked *LinkedSession) []SessionSummary {
	var out []SessionSummary

	// 1. Scan DSH sessions ($DSH_HOME/sessions/<projectKey>/<sessionId>/session.v4.jsonl | session.jsonl).
	dshRoot := filepath.Join(dshHome, "sessions")
	dshCount := 0
	_ = filepath.WalkDir(dshRoot, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		name := d.Name()
		if name != "session.v4.jsonl" && name != "session.jsonl" {
			return nil
		}
		if dshCount >= maxSessionScanFiles {
			return nil
		}
		dshCount++
		sum := parseDSHSessionFile(path)
		if linked != nil && linked.DSHPath == path {
			sum.Source = "linked"
			sum.Active = true
			sum.PigPath = linked.PigPath
		}
		out = append(out, sum)
		return nil
	})

	// 2. Scan PiG sessions (<pigAgentDir>/sessions/**/*.jsonl).
	pigDir := filepath.Join(pigAgentDir, "sessions")
	pigCount := 0
	_ = filepath.WalkDir(pigDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".jsonl") {
			return nil
		}
		if pigCount >= maxSessionScanFiles {
			return nil
		}
		pigCount++
		if linked != nil && linked.PigPath == path {
			return nil
		}
		sum := parsePigSessionFile(path)
		if activeSessionFile != "" && activeSessionFile == path {
			sum.Active = true
		}
		out = append(out, sum)
		return nil
	})

	sort.Slice(out, func(i, j int) bool {
		if out[i].Active != out[j].Active {
			return out[i].Active
		}
		return out[i].UpdatedAt > out[j].UpdatedAt
	})
	if len(out) > maxPublishedSessions {
		out = out[:maxPublishedSessions]
	}
	return out
}

func parseDSHSessionFile(path string) SessionSummary {
	dirID := filepath.Base(filepath.Dir(path))
	sum := SessionSummary{
		ID:      dirID,
		Source:  "dsh",
		Title:   "Untitled DSH session",
		Path:    path,
		DSHPath: path,
		LastSeq: -1,
	}
	if info, err := os.Stat(path); err == nil {
		sum.UpdatedAt = info.ModTime().UTC().Format(time.RFC3339)
	}

	f, err := os.Open(path)
	if err != nil {
		return sum
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxSessionLineBytes)
	lineNum := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		lineNum++
		if lineNum == 1 {
			var hdr DSHHeaderLine
			if err := json.Unmarshal([]byte(line), &hdr); err == nil && hdr.Type == "session" {
				if hdr.ID != "" {
					sum.ID = hdr.ID
				}
				if hdr.Cwd != "" {
					sum.Cwd = hdr.Cwd
				}
				if hdr.Origin != "" {
					sum.Origin = hdr.Origin
				}
				if hdr.AgentPreset != "" {
					sum.AgentPreset = hdr.AgentPreset
				}
				if hdr.CreatedAt > 0 && sum.UpdatedAt == "" {
					sum.UpdatedAt = time.UnixMilli(hdr.CreatedAt).UTC().Format(time.RFC3339)
				}
				continue
			}
		}

		var ev DSHSessionEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Seq > sum.LastSeq {
			sum.LastSeq = ev.Seq
		}
		if ev.Time > 0 {
			ts := time.UnixMilli(ev.Time).UTC().Format(time.RFC3339)
			if ts > sum.UpdatedAt {
				sum.UpdatedAt = ts
			}
		}
		switch ev.Type {
		case "session/title":
			if title := extractEventText(ev.Data, "title", "text"); title != "" {
				sum.Title = truncateRunes(firstLine(title), 72)
			}
		case "user/message":
			sum.MessageCount++
			if sum.Title == "Untitled DSH session" {
				if txt := extractEventText(ev.Data, "content", "text", "message"); txt != "" {
					sum.Title = truncateRunes(firstLine(txt), 72)
				}
			}
		case "assistant/message":
			sum.MessageCount++
		}
	}
	return sum
}

func parsePigSessionFile(path string) SessionSummary {
	base := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	sum := SessionSummary{
		ID:      base,
		Source:  "pig",
		Title:   "Untitled PiG session",
		Path:    path,
		PigPath: path,
	}
	if info, err := os.Stat(path); err == nil {
		sum.UpdatedAt = info.ModTime().UTC().Format(time.RFC3339)
	}

	f, err := os.Open(path)
	if err != nil {
		return sum
	}
	defer f.Close()

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxSessionLineBytes)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		t, _ := m["type"].(string)
		switch t {
		case "session":
			if id, _ := m["id"].(string); id != "" {
				sum.ID = id
			}
			if cwd, _ := m["cwd"].(string); cwd != "" {
				sum.Cwd = cwd
			}
		case "session_info":
			if name, _ := m["name"].(string); strings.TrimSpace(name) != "" {
				sum.Title = truncateRunes(strings.TrimSpace(name), 72)
			}
		case "message":
			sum.MessageCount++
			if sum.Title == "Untitled PiG session" {
				if msg, ok := m["message"].(map[string]any); ok {
					if role, _ := msg["role"].(string); role == "user" {
						if txt := extractAnyText(msg["content"]); txt != "" {
							sum.Title = truncateRunes(firstLine(txt), 72)
						}
					}
				}
			}
		}
	}
	return sum
}

// ReadDSHTranscript reads the HeaderLine and all user/assistant messages from a plaintext DSH JSONL session.
func ReadDSHTranscript(dshPath string) (DSHHeaderLine, []DSHTranscriptMessage, int, error) {
	f, err := os.Open(dshPath)
	if err != nil {
		return DSHHeaderLine{}, nil, -1, err
	}
	defer f.Close()

	var hdr DSHHeaderLine
	var msgs []DSHTranscriptMessage
	maxSeq := -1

	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), maxSessionLineBytes)
	lineNum := 0
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		lineNum++
		if lineNum == 1 {
			var parsed DSHHeaderLine
			if err := json.Unmarshal([]byte(line), &parsed); err == nil && parsed.Type == "session" {
				hdr = parsed
				continue
			}
		}

		var ev DSHSessionEvent
		if err := json.Unmarshal([]byte(line), &ev); err != nil {
			continue
		}
		if ev.Seq > maxSeq {
			maxSeq = ev.Seq
		}
		switch ev.Type {
		case "user/message":
			txt := extractEventText(ev.Data, "content", "text", "message")
			if txt != "" {
				msgs = append(msgs, DSHTranscriptMessage{
					Seq:     ev.Seq,
					Role:    "user",
					Content: txt,
					TimeMs:  ev.Time,
				})
			}
		case "assistant/message":
			txt := extractEventText(ev.Data, "content", "text", "message")
			if txt != "" {
				msgs = append(msgs, DSHTranscriptMessage{
					Seq:     ev.Seq,
					Role:    "assistant",
					Content: txt,
					TimeMs:  ev.Time,
				})
			}
		}
	}
	return hdr, msgs, maxSeq, sc.Err()
}

// AppendDSHTurn appends a DSH v4 SessionEvent (user/message or assistant/message)
// strictly append-only with monotonic seq and surfaceOp: "append", holding session.lock
// beside the session log without modifying any existing lines.
func AppendDSHTurn(dshPath, role, text string) (int, error) {
	text = strings.TrimSpace(text)
	if strings.TrimSpace(dshPath) == "" || text == "" {
		return -1, nil
	}

	evType := "user/message"
	if role == "assistant" {
		evType = "assistant/message"
	}

	dir := filepath.Dir(dshPath)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return -1, err
	}
	unlock, err := acquireSessionLock(filepath.Join(dir, "session.lock"))
	if err != nil {
		return -1, err
	}
	defer unlock()

	// Determine the current highest seq without mutating the file.
	nextSeq := 0
	if _, _, maxSeq, err := ReadDSHTranscript(dshPath); err == nil && maxSeq >= 0 {
		nextSeq = maxSeq + 1
	}

	ev := DSHSessionEvent{
		Type: evType,
		Seq:  nextSeq,
		Time: time.Now().UTC().UnixMilli(),
		Data: map[string]any{
			"role":    role,
			"content": text,
			"source":  "pig-dsh",
		},
		SurfaceOp: "append",
	}
	raw, err := json.Marshal(ev)
	if err != nil {
		return -1, err
	}

	f, err := os.OpenFile(dshPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return -1, err
	}
	defer f.Close()
	if _, err := f.Write(append(raw, '\n')); err != nil {
		return -1, err
	}
	return nextSeq, nil
}

// FindSessionByID resolves a session by exact ID or unique prefix.
func FindSessionByID(sessions []SessionSummary, query string) (SessionSummary, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return SessionSummary{}, fmt.Errorf("session id required")
	}
	var matches []SessionSummary
	for _, s := range sessions {
		if s.ID == q {
			return s, nil
		}
		if strings.HasPrefix(strings.ToLower(s.ID), strings.ToLower(q)) {
			matches = append(matches, s)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return SessionSummary{}, fmt.Errorf("ambiguous session prefix %q (%d matches)", q, len(matches))
	}
	return SessionSummary{}, fmt.Errorf("session %q not found", q)
}

func extractEventText(data map[string]any, keys ...string) string {
	if data == nil {
		return ""
	}
	for _, k := range keys {
		if txt := extractAnyText(data[k]); txt != "" {
			return txt
		}
	}
	return ""
}

func extractAnyText(v any) string {
	switch x := v.(type) {
	case string:
		return strings.TrimSpace(x)
	case []any:
		var parts []string
		for _, item := range x {
			if m, ok := item.(map[string]any); ok {
				if t, _ := m["text"].(string); strings.TrimSpace(t) != "" {
					parts = append(parts, strings.TrimSpace(t))
				}
			}
		}
		return strings.Join(parts, " ")
	case map[string]any:
		if t, _ := x["text"].(string); strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t)
		}
		if c, ok := x["content"]; ok {
			return extractAnyText(c)
		}
		return ""
	default:
		return ""
	}
}

func firstLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return strings.TrimSpace(s[:idx])
	}
	return strings.TrimSpace(s)
}

func truncateRunes(s string, maxLen int) string {
	r := []rune(s)
	if len(r) <= maxLen {
		return s
	}
	if maxLen <= 1 {
		return string(r[:maxLen])
	}
	return string(r[:maxLen-1]) + "…"
}
