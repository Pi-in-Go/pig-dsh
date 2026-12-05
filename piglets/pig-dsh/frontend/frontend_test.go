package frontend

import (
	"bytes"
	"encoding/json"
	"regexp"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

var sgrColorRegex = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestDSHFrontendStateGoalBarAndNoColorCompliance(t *testing.T) {
	var buf bytes.Buffer
	f := New()
	sess, err := f.Open(fe.Env{
		Out:     &buf,
		Columns: 120,
		Getenv: func(k string) string {
			if k == "NO_COLOR" {
				return "1"
			}
			if k == "LINES" {
				return "36"
			}
			return ""
		},
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer sess.Close()

	payload, _ := json.Marshal(DSHState{
		Version:      "0.1.0",
		ProfileName:  "web",
		Preset:       "ptc",
		Permission:   "read-only",
		PlanMode:     true,
		Goal:         GoalState{Objective: "Migrate Cordis plugin loader", Status: "active"},
		Model:        "deepseek-flash",
		Cwd:          "/tmp/workspace",
		GitBranch:    "main",
		ActiveJobs:   2,
		PluginsCount: 9,
	})

	buf.Reset()
	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{
			{
				Kind:   fe.Insert,
				Region: fe.RegionDock,
				ID:     "footer",
				Node: fe.Footer{
					Model:             "deepseek-flash",
					ExtensionStatuses: []string{"dsh-state:" + string(payload)},
				},
			},
			{
				Kind:   fe.Insert,
				Region: fe.RegionDock,
				ID:     "editor",
				Node:   fe.Editor{Text: "", Sendable: true},
			},
		},
	})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	rendered := buf.String()
	if strings.Contains(rendered, "dsh-state:") {
		t.Fatalf("raw dsh-state JSON leaked into terminal output")
	}
	for _, want := range []string{"PiG-DSH", "[PLAN:read-only]", "preset:ptc", "GOAL [active]: Migrate Cordis plugin loader", "plugins:9", "jobs:2"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("rendered output missing %q", want)
		}
	}
	if matches := sgrColorRegex.FindAllString(rendered, -1); len(matches) > 0 {
		t.Fatalf("NO_COLOR=1 emitted %d SGR color sequences: %v", len(matches), matches[:min(5, len(matches))])
	}
}

func TestShiftTabCyclesPermissionAndLeftTogglesRail(t *testing.T) {
	var sent []string
	var buf bytes.Buffer
	f := Frontend()
	sess, err := f.Open(fe.Env{
		Out:     &buf,
		Columns: 120,
		Getenv: func(k string) string {
			if k == "LINES" {
				return "36"
			}
			return ""
		},
		Send: func(text string) {
			sent = append(sent, text)
		},
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer sess.Close()

	if !sess.HandleInput("\x1b[Z") {
		t.Fatalf("expected Shift+Tab to be handled")
	}
	if len(sent) != 1 || sent[0] != "/permission cycle" {
		t.Fatalf("expected /permission cycle, got %v", sent)
	}

	// Toggle left-split Sessions/Plugins rail with Left arrow.
	buf.Reset()
	if !sess.HandleInput("\x1b[D") {
		t.Fatalf("expected Left arrow to toggle Sessions/Plugins rail")
	}
	if !strings.Contains(buf.String(), "SESSIONS & PLUGINS") {
		t.Fatalf("expected rail header after Left arrow toggle")
	}
}

func TestResizeSafetyAcrossBreakpoints(t *testing.T) {
	for _, sz := range [][2]int{{120, 36}, {80, 24}, {60, 18}} {
		var buf bytes.Buffer
		sess, err := New().Open(fe.Env{
			Out:     &buf,
			Columns: sz[0],
			Getenv: func(k string) string {
				if k == "LINES" {
					return strings.TrimSpace(string(rune('0'+sz[1]/10)) + string(rune('0'+sz[1]%10)))
				}
				return ""
			},
		})
		if err != nil {
			t.Fatalf("Open %dx%d failed: %v", sz[0], sz[1], err)
		}
		buf.Reset()
		err = sess.Apply(fe.Frame{
			Ops: []fe.Op{
				{Kind: fe.Insert, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "", Sendable: true}},
			},
		})
		_ = sess.Close()
		if err != nil {
			t.Fatalf("Apply %dx%d failed: %v", sz[0], sz[1], err)
		}
		if !strings.Contains(buf.String(), "PiG-DSH") {
			t.Fatalf("expected PiG-DSH header at %dx%d", sz[0], sz[1])
		}
	}
}
