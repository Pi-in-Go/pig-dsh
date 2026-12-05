package frontend

import (
	"bytes"
	"encoding/json"
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var sgrColorRegex = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func containsBraille(s string) bool {
	for _, r := range s {
		if r >= 0x2800 && r <= 0x28FF {
			return true
		}
	}
	return false
}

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
	if !containsBraille(rendered) {
		t.Fatalf("expected canonical braille watermark on empty startup even with NO_COLOR=1")
	}
	if matches := sgrColorRegex.FindAllString(rendered, -1); len(matches) > 0 {
		t.Fatalf("NO_COLOR=1 emitted %d SGR color sequences: %v", len(matches), matches[:min(5, len(matches))])
	}
}

func TestWatermarkFromFrameMarkAndDisappearance(t *testing.T) {
	var buf bytes.Buffer
	sess, err := New().Open(fe.Env{
		Out:     &buf,
		Columns: 120,
		Getenv: func(k string) string {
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

	// Build a custom 16x14 Frame.Mark with bright eye whites & dark outline.
	var pixels []fe.MarkPixel
	for y, row := range canonicalPigMascot {
		for x := 0; x < len(row); x++ {
			switch row[x] {
			case '.':
				continue
			case 'O', 'K':
				pixels = append(pixels, fe.MarkPixel{X: x, Y: y, Color: "#101010"})
			case 'W':
				pixels = append(pixels, fe.MarkPixel{X: x, Y: y, Color: "#FFFFFF"})
			default:
				pixels = append(pixels, fe.MarkPixel{X: x, Y: y, Color: "#F4A4B8"})
			}
		}
	}

	buf.Reset()
	err = sess.Apply(fe.Frame{
		Mark: &fe.Mark{Width: 16, Height: 14, Pixels: pixels},
		Ops: []fe.Op{
			{Kind: fe.Insert, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "", Sendable: true}},
		},
	})
	if err != nil {
		t.Fatalf("Apply empty startup failed: %v", err)
	}
	if !containsBraille(buf.String()) {
		t.Fatalf("expected braille watermark on empty startup with Frame.Mark")
	}

	// Typing hides the watermark automatically.
	buf.Reset()
	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{
			{Kind: fe.Update, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "hello dsh", Sendable: true}},
		},
	})
	if err != nil {
		t.Fatalf("Apply typing failed: %v", err)
	}
	if containsBraille(buf.String()) {
		t.Fatalf("expected watermark to disappear once user types in composer")
	}

	// Clearing editor while a turn exists keeps watermark hidden.
	buf.Reset()
	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{
			{Kind: fe.Update, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "", Sendable: true}},
			{Kind: fe.Insert, Region: fe.RegionMain, ID: "turn-1", Node: fe.MarkdownText{Text: "Assistant reply"}},
		},
	})
	if err != nil {
		t.Fatalf("Apply turn failed: %v", err)
	}
	if containsBraille(buf.String()) {
		t.Fatalf("expected watermark to stay hidden once a turn exists")
	}
}

func TestLightAndDarkThemeBlendingAndDiffColors(t *testing.T) {
	var buf bytes.Buffer
	sess, err := New().Open(fe.Env{
		Out:     &buf,
		Columns: 120,
		Getenv: func(k string) string {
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
	ds := sess.(*dshSession)

	diffText := "@@ -1,2 +1,2 @@\n-old line\n+new line\n"

	// Dark theme with explicit pageBg.
	buf.Reset()
	err = sess.Apply(fe.Frame{
		Theme: &fe.Theme{Dark: true, Colors: map[string]string{"pageBg": "#10141A"}},
		Ops: []fe.Op{
			{Kind: fe.Insert, Region: fe.RegionMain, ID: "tool-1", Node: fe.ToolCard{
				Name:   "edit",
				Header: "edit main.go",
				Status: fe.ToolDone,
				Diff:   &fe.Diff{Text: diffText},
			}},
		},
	})
	if err != nil {
		t.Fatalf("Apply dark failed: %v", err)
	}
	darkOut := buf.String()
	darkPal := ds.paletteLocked()
	if !darkPal.isDark || darkPal.termBg != (rgbColor{0x10, 0x14, 0x1A}) {
		t.Fatalf("dark palette mismatch: %+v", darkPal)
	}
	if !strings.Contains(darkOut, bgDiffAddDark) || !strings.Contains(darkOut, bgDiffDelDark) {
		t.Fatalf("expected dark diff backgrounds (#213A2B/#4A221D) in dark mode output")
	}

	// Light theme with explicit pageBg.
	buf.Reset()
	err = sess.Apply(fe.Frame{
		Theme: &fe.Theme{Dark: false, Colors: map[string]string{"pageBg": "#FAFBFD"}},
	})
	if err != nil {
		t.Fatalf("Apply light failed: %v", err)
	}
	lightOut := buf.String()
	lightPal := ds.paletteLocked()
	if lightPal.isDark || lightPal.termBg != (rgbColor{0xFA, 0xFB, 0xFD}) {
		t.Fatalf("light palette mismatch: %+v", lightPal)
	}
	if !strings.Contains(lightOut, bgDiffAddLight) || !strings.Contains(lightOut, bgDiffDelLight) {
		t.Fatalf("expected light diff backgrounds (#DAFBE1/#FFEBE9) in light mode output")
	}
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) Reset() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf.Reset()
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func TestWorkingShimmerSpinnerLifecycle(t *testing.T) {
	var buf syncBuffer
	sess, err := New().Open(fe.Env{
		Out:     &buf,
		Columns: 120,
		Getenv: func(k string) string {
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
	ds := sess.(*dshSession)

	buf.Reset()
	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{
			{
				Kind:   fe.Insert,
				Region: fe.RegionDock,
				ID:     "working",
				Node:   fe.Working{Message: "Working", StartedAt: time.Now().Add(-3 * time.Second)},
			},
			{Kind: fe.Insert, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "", Sendable: true}},
		},
	})
	if err != nil {
		t.Fatalf("Apply working failed: %v", err)
	}
	rendered := tui.StripTerminalSequences(buf.String())
	if !strings.Contains(rendered, "Working (") || !strings.Contains(rendered, "esc to interrupt)") {
		t.Fatalf("expected working shimmer row 'Working (<elapsed>s • esc to interrupt)', got: %q", rendered)
	}

	// Wait for at least one 100ms spinner tick.
	time.Sleep(160 * time.Millisecond)
	ds.mu.Lock()
	ticks := ds.spinnerTick
	running := ds.spinRunning
	ds.mu.Unlock()
	if ticks < 1 || !running {
		t.Fatalf("expected spinner goroutine to tick while working (ticks=%d running=%v)", ticks, running)
	}

	// Removing Working stops the spinner cleanly.
	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{{Kind: fe.Remove, Region: fe.RegionDock, ID: "working"}},
	})
	if err != nil {
		t.Fatalf("Apply remove working failed: %v", err)
	}
	ds.mu.Lock()
	runningAfter := ds.spinRunning
	ds.mu.Unlock()
	if runningAfter {
		t.Fatalf("expected spinner goroutine to stop after Working removed")
	}
}

func TestThreeColumnAppFrameRailsAndTakeover(t *testing.T) {
	wsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(wsDir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatalf("write temp file: %v", err)
	}

	var sent []string
	var buf bytes.Buffer
	sess, err := Frontend().Open(fe.Env{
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

	payload, _ := json.Marshal(DSHState{
		Version:      "0.1.0",
		ProfileName:  "web",
		Preset:       "cordis",
		Permission:   "workspace-write",
		Goal:         GoalState{Objective: "Ship 3-col AppFrame", Status: "active"},
		Model:        "deepseek-reasoner",
		Cwd:          wsDir,
		ActiveJobs:   1,
		TotalJobs:    3,
		PluginsCount: 2,
		Plugins: []PluginEntry{
			{ID: "cordis-core", Enabled: true, Source: "base"},
			{ID: "cordis-web", Enabled: false, Source: "profile"},
		},
		Sessions: []SessionSummary{
			{ID: "dsh-sess-1", Source: "dsh", Title: "Refactor parser", Active: true},
			{ID: "dsh-sess-2", Source: "pig", Title: "Audit tests"},
		},
	})

	err = sess.Apply(fe.Frame{
		Ops: []fe.Op{
			{
				Kind:   fe.Insert,
				Region: fe.RegionDock,
				ID:     "footer",
				Node:   fe.Footer{ExtensionStatuses: []string{"dsh-state:" + string(payload)}},
			},
			{Kind: fe.Insert, Region: fe.RegionDock, ID: "editor", Node: fe.Editor{Text: "", Sendable: true}},
		},
	})
	if err != nil {
		t.Fatalf("Apply failed: %v", err)
	}

	// Open left Sessions/Plugins rail via ← on empty composer.
	buf.Reset()
	if !sess.HandleInput("\x1b[D") {
		t.Fatalf("expected Left arrow to open left rail")
	}
	if !strings.Contains(buf.String(), "SESSIONS & PLUGINS") || !strings.Contains(buf.String(), "Refactor parser") {
		t.Fatalf("expected Sessions rail contents")
	}

	// Open right DockKit rail simultaneously via Ctrl+x d (at 120x36 both columns render!).
	buf.Reset()
	if !sess.HandleInput("\x18") || !sess.HandleInput("d") {
		t.Fatalf("expected Ctrl+x d to open right DockKit rail")
	}
	bothOut := buf.String()
	for _, want := range []string{"SESSIONS & PLUGINS", "DOCKKIT", "Ship 3-col AppFrame", "active: 1 / total: 3", "cordis", "README.md"} {
		if !strings.Contains(bothOut, want) {
			t.Fatalf("expected 3-col AppFrame at 120x36 to contain %q", want)
		}
	}

	// Close right rail with Esc, then test left rail Tab → Plugins, Tab → Sessions, Down, Enter → /takeover dsh-sess-2.
	if !sess.HandleInput("\x1b") {
		t.Fatalf("expected Esc to close right DockKit rail")
	}
	buf.Reset()
	if !sess.HandleInput("\t") {
		t.Fatalf("expected Tab to switch to Plugins tab")
	}
	if !strings.Contains(buf.String(), "cordis-core") {
		t.Fatalf("expected Plugins tab to display cordis-core")
	}
	if !sess.HandleInput("\t") {
		t.Fatalf("expected Tab to switch back to Sessions tab")
	}
	if !sess.HandleInput("\x1b[B") {
		t.Fatalf("expected Down arrow in left rail")
	}
	if !sess.HandleInput("\r") {
		t.Fatalf("expected Enter in left rail to trigger /takeover")
	}
	if len(sent) != 1 || sent[0] != "/takeover dsh-sess-2" {
		t.Fatalf("expected /takeover dsh-sess-2, got %v", sent)
	}
}

func TestShortcutsDrawerAndShiftTab(t *testing.T) {
	var sent []string
	var buf bytes.Buffer
	sess, err := Frontend().Open(fe.Env{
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

	// Open ? shortcuts drawer on empty composer.
	buf.Reset()
	if !sess.HandleInput("?") {
		t.Fatalf("expected ? to open shortcuts drawer")
	}
	out := buf.String()
	for _, want := range []string{"Shortcuts", "Shift+Tab", "Ctrl+X a", "Ctrl+X d", "Ctrl+T / Ctrl+O"} {
		if !strings.Contains(out, want) {
			t.Fatalf("shortcuts drawer missing %q", want)
		}
	}

	// Esc closes shortcuts drawer.
	buf.Reset()
	if !sess.HandleInput("\x1b") {
		t.Fatalf("expected Esc to close shortcuts drawer")
	}
	if strings.Contains(buf.String(), "Shortcuts") {
		t.Fatalf("expected shortcuts drawer to close on Esc")
	}
}

func TestResizeSafetyAcrossBreakpoints(t *testing.T) {
	for _, sz := range [][2]int{{120, 36}, {100, 30}, {80, 24}, {60, 18}} {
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
