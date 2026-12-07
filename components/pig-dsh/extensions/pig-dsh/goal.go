package pigdsh

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const (
	pigDSHStateDirName = ".dsh-pig"
	goalFileName       = "goal.json"
	feedbackFileName   = "feedback.jsonl"
)

// GoalStatus represents the lifecycle state of a DSH long-running goal.
type GoalStatus string

const (
	GoalStatusNone   GoalStatus = ""
	GoalStatusActive GoalStatus = "active"
	GoalStatusPaused GoalStatus = "paused"
)

// GoalState stores the persisted GoalBar objective for a workspace.
type GoalState struct {
	Objective string     `json:"objective,omitempty"`
	Status    GoalStatus `json:"status,omitempty"`
	UpdatedAt string     `json:"updatedAt,omitempty"`
}

// FeedbackEntry records a /feedback submission in .dsh-pig/feedback.jsonl.
type FeedbackEntry struct {
	Timestamp string `json:"timestamp"`
	Text      string `json:"text"`
	Preset    string `json:"preset,omitempty"`
	PermMode  string `json:"permissionPreset,omitempty"`
	SessionID string `json:"sessionId,omitempty"`
}

// LoadGoal loads the persisted GoalBar state from <cwd>/.dsh-pig/goal.json.
// Callers must gate project goal loading on explicit project trust (see LoadGoalWithTrust).
func LoadGoal(cwd string) GoalState {
	return LoadGoalWithTrust(cwd, true)
}

// LoadGoalWithTrust loads <cwd>/.dsh-pig/goal.json only when projectTrusted is true.
func LoadGoalWithTrust(cwd string, projectTrusted bool) GoalState {
	if !projectTrusted || strings.TrimSpace(cwd) == "" {
		return GoalState{}
	}
	raw, err := os.ReadFile(filepath.Join(cwd, pigDSHStateDirName, goalFileName))
	if err != nil {
		return GoalState{}
	}
	var g GoalState
	if err := json.Unmarshal(raw, &g); err != nil {
		return GoalState{}
	}
	if strings.TrimSpace(g.Objective) == "" {
		return GoalState{}
	}
	if g.Status == "" {
		g.Status = GoalStatusActive
	}
	return g
}

// HasProjectGoal reports whether <cwd>/.dsh-pig/goal.json contains a non-empty goal.
func HasProjectGoal(cwd string) bool {
	return LoadGoalWithTrust(cwd, true).Objective != ""
}

// SaveGoal persists the GoalBar state to <cwd>/.dsh-pig/goal.json (or removes it when cleared).
func SaveGoal(cwd string, g GoalState) error {
	if strings.TrimSpace(cwd) == "" {
		return nil
	}
	dir := filepath.Join(cwd, pigDSHStateDirName)
	path := filepath.Join(dir, goalFileName)
	if strings.TrimSpace(g.Objective) == "" || g.Status == GoalStatusNone {
		err := os.Remove(path)
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	g.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
	raw, err := json.MarshalIndent(g, "", "  ")
	if err != nil {
		return err
	}
	perm := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		perm = info.Mode().Perm()
	}
	return os.WriteFile(path, append(raw, '\n'), perm)
}

// AppendFeedback appends a feedback entry to <cwd>/.dsh-pig/feedback.jsonl.
func AppendFeedback(cwd string, entry FeedbackEntry) error {
	if strings.TrimSpace(cwd) == "" {
		return fmt.Errorf("workspace directory required")
	}
	if strings.TrimSpace(entry.Text) == "" {
		return fmt.Errorf("feedback text required")
	}
	dir := filepath.Join(cwd, pigDSHStateDirName)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	if entry.Timestamp == "" {
		entry.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	raw, err := json.Marshal(entry)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(dir, feedbackFileName), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.Write(append(raw, '\n'))
	return err
}
