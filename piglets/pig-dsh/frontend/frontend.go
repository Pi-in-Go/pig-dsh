package frontend

import (
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
	ternfe "github.com/MichaelKinsy/pigpen/piglets/pig-tern/frontend"
)

const (
	dshStatePrefix = "dsh-state:"
	defaultCols    = 80
	defaultRows    = 24
	minRenderCols  = 12
	minRenderRows  = 5
)

// GoalState mirrors the GoalBar state published by the pig-dsh extension.
type GoalState struct {
	Objective string `json:"objective,omitempty"`
	Status    string `json:"status,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// PluginEntry mirrors a Cordis plugin entry published by the pig-dsh extension.
type PluginEntry struct {
	ID      string `json:"id"`
	Package string `json:"package,omitempty"`
	Enabled bool   `json:"enabled"`
	Source  string `json:"source"`
}

// SessionSummary mirrors a discovered session published by the pig-dsh extension.
type SessionSummary struct {
	ID           string `json:"id"`
	Source       string `json:"source"`
	Title        string `json:"title"`
	AgentPreset  string `json:"agentPreset,omitempty"`
	Active       bool   `json:"active,omitempty"`
	MessageCount int    `json:"messageCount,omitempty"`
}

// DSHState mirrors the JSON snapshot published by the pig-dsh extension.
type DSHState struct {
	Version            string           `json:"version"`
	ProfileName        string           `json:"profileName"`
	Preset             string           `json:"preset"`
	Permission         string           `json:"permission"`
	PlanMode           bool             `json:"planMode"`
	PlanFocus          string           `json:"planFocus,omitempty"`
	Goal               GoalState        `json:"goal,omitempty"`
	Model              string           `json:"model"`
	Cwd                string           `json:"cwd"`
	GitBranch          string           `json:"gitBranch"`
	GitDirty           bool             `json:"gitDirty"`
	ActiveJobs         int              `json:"activeJobs"`
	TotalJobs          int              `json:"totalJobs"`
	PluginsCount       int              `json:"pluginsCount"`
	Plugins            []PluginEntry    `json:"plugins,omitempty"`
	LinkedSession      string           `json:"linkedSession,omitempty"`
	Sessions           []SessionSummary `json:"sessions,omitempty"`
	WebURL             string           `json:"webUrl,omitempty"`
	CredentialsPresent bool             `json:"credentialsPresent,omitempty"`
	Warnings           []string         `json:"warnings,omitempty"`
}

// Frontend is the factory symbol discovered by PiG's fused Piglet builder.
func Frontend() fe.Frontend {
	return ternfe.Or(newDSHNativeFrontend(), &dshFrontend{})
}

// New returns the pig-dsh native PiG D91 TUI frontend (Tern-native with ANSI fallback).
func New() fe.Frontend {
	return Frontend()
}

type dshFrontend struct{}

func (f *dshFrontend) Open(env fe.Env) (fe.Session, error) {
	getenv := env.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	if getenv("PIG_DSH_STOCK_TUI") == "1" {
		return nil, nil
	}

	cols, rows := resolveInitialSize(env.Columns, getenv)
	noColor := getenv("NO_COLOR") != ""
	mouseEnabled := getenv("PIG_DSH_NO_MOUSE") != "1"

	s := &dshSession{
		env:          env,
		out:          env.Out,
		getenv:       getenv,
		cols:         cols,
		rows:         rows,
		noColor:      noColor,
		mouseEnabled: mouseEnabled,
		railOpen:     false,
		dockOpen:     false,
		nodes: map[fe.Region][]treeNode{
			fe.RegionMain:    nil,
			fe.RegionDock:    nil,
			fe.RegionOverlay: nil,
		},
		overlayCache: make(map[string]fe.Overlay),
		stopCh:       make(chan struct{}),
		state: DSHState{
			Version:     "0.1.0",
			ProfileName: "web",
			Preset:      "standard",
			Permission:  "workspace-write",
		},
	}

	s.enterAltScreenLocked()
	s.startResizeWatcher()
	return s, nil
}

func resolveInitialSize(envCols int, getenv func(string) string) (cols, rows int) {
	if qCols, qRows, ok := queryTerminalSize(); ok && qCols > 0 && qRows > 0 {
		return qCols, qRows
	}
	cols = envCols
	if cols <= 0 {
		if v, err := strconv.Atoi(strings.TrimSpace(getenv("COLUMNS"))); err == nil && v > 0 {
			cols = v
		}
	}
	if cols <= 0 {
		cols = defaultCols
	}
	if v, err := strconv.Atoi(strings.TrimSpace(getenv("LINES"))); err == nil && v > 0 {
		rows = v
	}
	if rows <= 0 {
		rows = defaultRows
	}
	return cols, rows
}

type treeNode struct {
	ID   string
	Node fe.Node
}

type dshSession struct {
	mu           sync.Mutex
	env          fe.Env
	out          io.Writer
	getenv       func(string) string
	cols         int
	rows         int
	noColor      bool
	mouseEnabled bool
	altActive    bool
	suspended    bool
	closed       bool

	// AppFrame interactive rails & drawers
	railOpen         bool
	dockOpen         bool
	lastRailOpened   string // "left" or "right" (used at 86 <= cols < 112 and < 86)
	leftRailTab      int
	leftRailSelected int
	shortcutsOpen    bool
	expandTools      bool
	ctrlXPrefix      bool

	nodes        map[fe.Region][]treeNode
	theme        *fe.Theme
	mark         *fe.Mark
	sessionFile  string
	programState string

	state          DSHState
	hasState       bool
	lastFooter     *fe.Footer
	lastEditor     *fe.Editor
	overlayCache   map[string]fe.Overlay
	overlayOrder   []string
	activeOverlays map[string]struct{}

	scrollOffset int
	spinnerTick  int
	workingSince time.Time
	stopCh       chan struct{}
	stopOnce     sync.Once
	spinStopCh   chan struct{}
	spinRunning  bool
	lastPaint    string
}

var (
	_ fe.Session                     = (*dshSession)(nil)
	_ fe.ScreenSession               = (*dshSession)(nil)
	_ fe.ProgramStatusSession        = (*dshSession)(nil)
	_ fe.StructuredTranscriptSession = (*dshSession)(nil)
)

func (s *dshSession) StructuredTranscript() fe.StructuredTranscriptOptions {
	return fe.StructuredTranscriptOptions{
		Toasts:         true,
		AssistantTurns: true,
		FormCards:      true,
	}
}

func (s *dshSession) startResizeWatcher() {
	go watchResize(s.stopCh, func(cols, rows int) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || s.suspended {
			return
		}
		if cols > 0 && rows > 0 && (cols != s.cols || rows != s.rows) {
			s.cols = cols
			s.rows = rows
			s.paintLocked()
		}
	})
}

func (s *dshSession) refreshSizeLocked() {
	if qCols, qRows, ok := queryTerminalSize(); ok && qCols > 0 && qRows > 0 {
		s.cols = qCols
		s.rows = qRows
		return
	}
	if s.cols <= 0 {
		s.cols = defaultCols
	}
	if s.rows <= 0 {
		s.rows = defaultRows
	}
}

func (s *dshSession) enterAltScreenLocked() {
	if s.out == nil || s.altActive {
		return
	}
	var seq strings.Builder
	seq.WriteString("\x1b[?1049h\x1b[?7l\x1b[?25l\x1b[2J\x1b[H")
	if s.mouseEnabled {
		seq.WriteString("\x1b[?1000h\x1b[?1006h")
	}
	_, _ = io.WriteString(s.out, seq.String())
	s.altActive = true
}

func (s *dshSession) leaveAltScreenLocked() {
	if s.out == nil || !s.altActive {
		return
	}
	var seq strings.Builder
	if s.mouseEnabled {
		seq.WriteString("\x1b[?1006l\x1b[?1000l")
	}
	seq.WriteString("\x1b[0m\x1b[?7h\x1b[?25h\x1b[?1049l")
	_, _ = io.WriteString(s.out, seq.String())
	s.altActive = false
}

func (s *dshSession) InputReady() {}

func (s *dshSession) Columns() (main, dock int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refreshSizeLocked()
	w := s.cols
	if w < minRenderCols {
		w = minRenderCols
	}
	return w, w
}

func (s *dshSession) Screen() (fe.Screen, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.suspended {
		return fe.Screen{}, false
	}
	s.refreshSizeLocked()
	return fe.Screen{
		Columns: s.cols,
		Rows:    s.rows,
	}, true
}

func (s *dshSession) ProgramStatus(report string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.programState = report
}

func (s *dshSession) Apply(frame fe.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.refreshSizeLocked()

	if frame.SessionFile != nil {
		s.sessionFile = *frame.SessionFile
	}
	if frame.Theme != nil {
		t := *frame.Theme
		if frame.Theme.Colors != nil {
			t.Colors = make(map[string]string, len(frame.Theme.Colors))
			for k, v := range frame.Theme.Colors {
				t.Colors[k] = v
			}
		}
		s.theme = &t
	}
	if frame.Mark != nil {
		cp := *frame.Mark
		if len(frame.Mark.Pixels) > 0 {
			cp.Pixels = make([]fe.MarkPixel, len(frame.Mark.Pixels))
			copy(cp.Pixels, frame.Mark.Pixels)
		}
		s.mark = &cp
	}

	for _, op := range frame.Ops {
		s.applyOpLocked(op)
	}

	s.syncDerivedStateLocked()
	s.syncSpinnerLocked()
	if !s.suspended {
		s.paintLocked()
	}
	return nil
}

func (s *dshSession) applyOpLocked(op fe.Op) {
	list := s.nodes[op.Region]
	switch op.Kind {
	case fe.Insert:
		idx := op.Index
		if idx < 0 {
			idx = 0
		}
		if idx > len(list) {
			idx = len(list)
		}
		item := treeNode{ID: op.ID, Node: op.Node}
		list = append(list, treeNode{})
		copy(list[idx+1:], list[idx:])
		list[idx] = item
		s.nodes[op.Region] = list
	case fe.Update:
		for i := range list {
			if list[i].ID == op.ID {
				list[i].Node = op.Node
				s.nodes[op.Region] = list
				return
			}
		}
		s.nodes[op.Region] = append(list, treeNode{ID: op.ID, Node: op.Node})
	case fe.Remove:
		for i := range list {
			if list[i].ID == op.ID {
				list = append(list[:i], list[i+1:]...)
				s.nodes[op.Region] = list
				break
			}
		}
		if op.Region == fe.RegionOverlay {
			delete(s.overlayCache, op.ID)
			s.removeOverlayOrderLocked(op.ID)
		}
	}
}

func (s *dshSession) removeOverlayOrderLocked(id string) {
	for i, existing := range s.overlayOrder {
		if existing == id {
			s.overlayOrder = append(s.overlayOrder[:i], s.overlayOrder[i+1:]...)
			return
		}
	}
}

func (s *dshSession) syncDerivedStateLocked() {
	if s.activeOverlays == nil {
		s.activeOverlays = make(map[string]struct{})
	}
	clear(s.activeOverlays)
	for _, n := range s.nodes[fe.RegionOverlay] {
		ov, ok := n.Node.(fe.Overlay)
		if !ok {
			continue
		}
		s.activeOverlays[n.ID] = struct{}{}
		if len(ov.Lines) > 0 {
			s.overlayCache[n.ID] = ov
			found := false
			for _, id := range s.overlayOrder {
				if id == n.ID {
					found = true
					break
				}
			}
			if !found {
				s.overlayOrder = append(s.overlayOrder, n.ID)
			}
		}
	}

	for _, n := range s.nodes[fe.RegionDock] {
		switch v := n.Node.(type) {
		case fe.Editor:
			cp := v
			s.lastEditor = &cp
		case fe.Footer:
			sanitized := s.extractStateLocked(v)
			s.lastFooter = &sanitized
		}
	}
}

func (s *dshSession) extractStateLocked(f fe.Footer) fe.Footer {
	if len(f.ExtensionStatuses) == 0 {
		return f
	}
	cleaned := make([]string, 0, len(f.ExtensionStatuses))
	for _, raw := range f.ExtensionStatuses {
		plain := strings.TrimSpace(tui.StripTerminalSequences(raw))
		if idx := strings.Index(plain, dshStatePrefix); idx >= 0 {
			payload := strings.TrimSpace(plain[idx+len(dshStatePrefix):])
			var parsed DSHState
			if err := json.Unmarshal([]byte(payload), &parsed); err == nil {
				s.state = parsed
				s.hasState = true
			}
			// Never leak raw dsh-state JSON onto the terminal.
			continue
		}
		if plain != "" {
			cleaned = append(cleaned, raw)
		}
	}
	f.ExtensionStatuses = cleaned
	return f
}

func (s *dshSession) activeWorkingLocked() *fe.Working {
	for _, n := range s.nodes[fe.RegionDock] {
		if w, ok := n.Node.(fe.Working); ok {
			cp := w
			return &cp
		}
	}
	return nil
}

func (s *dshSession) hasWorkingLocked() bool {
	return s.activeWorkingLocked() != nil
}

func (s *dshSession) syncSpinnerLocked() {
	working := s.hasWorkingLocked()
	if working {
		if s.workingSince.IsZero() {
			s.workingSince = time.Now()
		}
	} else {
		s.workingSince = time.Time{}
	}

	if working && !s.spinRunning && !s.closed && !s.suspended {
		stop := make(chan struct{})
		s.spinStopCh = stop
		s.spinRunning = true
		go func() {
			ticker := time.NewTicker(100 * time.Millisecond)
			defer ticker.Stop()
			for {
				select {
				case <-stop:
					return
				case <-s.stopCh:
					return
				case <-ticker.C:
					s.mu.Lock()
					if s.closed || s.suspended || !s.hasWorkingLocked() {
						if s.spinStopCh == stop {
							s.spinRunning = false
							s.spinStopCh = nil
						}
						s.mu.Unlock()
						return
					}
					s.spinnerTick++
					s.paintLocked()
					s.mu.Unlock()
				}
			}
		}()
	} else if !working && s.spinRunning {
		close(s.spinStopCh)
		s.spinStopCh = nil
		s.spinRunning = false
	}
}

func (s *dshSession) HandleInput(data string) bool {
	if data == "" || tui.IsKeyRelease(data) {
		return false
	}

	var sendCmd string
	var sendFn func(string)
	handled := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		if s.closed || s.suspended {
			return false
		}
		if s.hasCapturingOverlayLocked() || s.hasActiveSelectorOrSettingsLocked() {
			return false
		}

		// Handle Ctrl+X chord prefix (Ctrl+x a = left rail, Ctrl+x d = right DockKit rail).
		if s.ctrlXPrefix {
			s.ctrlXPrefix = false
			if isRuneKey(data, "a") {
				s.toggleLeftRailLocked()
				s.paintLocked()
				return true
			}
			if isRuneKey(data, "d") {
				s.toggleRightRailLocked()
				s.paintLocked()
				return true
			}
		}
		if tui.MatchesKey(data, tui.Key.Ctrl("x")) {
			s.ctrlXPrefix = true
			return true
		}

		// Shortcuts drawer focus when open.
		if s.shortcutsOpen {
			if isEscapeKey(data) || isRuneKey(data, "?") {
				s.shortcutsOpen = false
				s.paintLocked()
				return true
			}
		}

		// Ctrl+T / Ctrl+O toggle tool card expansion.
		if tui.MatchesKey(data, tui.Key.Ctrl("t")) || tui.MatchesKey(data, tui.Key.Ctrl("o")) {
			s.expandTools = !s.expandTools
			s.paintLocked()
			return true
		}

		// Left Sessions & Plugins rail focus when open (takes priority if open and focused).
		if s.railOpen && (!s.dockOpen || s.lastRailOpened == "left") {
			if h, cmd, fn := s.handleLeftRailInputLocked(data); h {
				sendCmd = cmd
				sendFn = fn
				return true
			}
		}

		// Right DockKit rail focus when open.
		if s.dockOpen && (!s.railOpen || s.lastRailOpened == "right") {
			if s.handleRightRailInputLocked(data) {
				return true
			}
		}

		// Shift+Tab cycles the DSH permission preset via /permission cycle.
		if isShiftTabKey(data) {
			if s.env.Send != nil {
				sendCmd = "/permission cycle"
				sendFn = s.env.Send
			}
			return true
		}

		// Empty composer shortcuts: ? (shortcuts drawer), ← (left rail), → (right DockKit rail).
		editorEmpty := s.lastEditor == nil || strings.TrimSpace(s.lastEditor.Text) == ""
		if editorEmpty {
			if isRuneKey(data, "?") {
				s.shortcutsOpen = !s.shortcutsOpen
				s.paintLocked()
				return true
			}
			if isLeftKey(data) {
				s.toggleLeftRailLocked()
				s.paintLocked()
				return true
			}
			if isRightKey(data) {
				s.toggleRightRailLocked()
				s.paintLocked()
				return true
			}
		}

		// PageUp / PageDown scroll the conversation viewport.
		if tui.MatchesKey(data, tui.Key.PageUp) {
			s.scrollOffset += max(1, s.rows/2)
			s.paintLocked()
			return true
		}
		if tui.MatchesKey(data, tui.Key.PageDown) {
			s.scrollOffset -= max(1, s.rows/2)
			if s.scrollOffset < 0 {
				s.scrollOffset = 0
			}
			s.paintLocked()
			return true
		}
		return false
	}()

	if sendCmd != "" && sendFn != nil {
		sendFn(sendCmd)
	}
	return handled
}

func (s *dshSession) toggleLeftRailLocked() {
	s.railOpen = !s.railOpen
	if s.railOpen {
		s.shortcutsOpen = false
		s.lastRailOpened = "left"
		s.leftRailSelected = 0
		for i, sess := range s.state.Sessions {
			if sess.Active {
				s.leftRailSelected = i
				break
			}
		}
	} else if s.dockOpen {
		s.lastRailOpened = "right"
	}
}

func (s *dshSession) toggleRightRailLocked() {
	s.dockOpen = !s.dockOpen
	if s.dockOpen {
		s.shortcutsOpen = false
		s.lastRailOpened = "right"
	} else if s.railOpen {
		s.lastRailOpened = "left"
	}
}

func isShiftTabKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Shift("tab")) || data == "\x1b[Z"
}

func isTabKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Tab) || data == "\t"
}

func isEscapeKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Escape) || data == "\x1b"
}

func isEnterKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Enter) || data == "\r" || data == "\n"
}

func isLeftKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Left) || data == "\x1b[D"
}

func isRightKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Right) || data == "\x1b[C"
}

func isUpKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Up) || data == "\x1b[A"
}

func isDownKey(data string) bool {
	return tui.MatchesKey(data, tui.Key.Down) || data == "\x1b[B"
}

func isRuneKey(data, r string) bool {
	return data == r || tui.MatchesKey(data, r)
}

func (s *dshSession) hasCapturingOverlayLocked() bool {
	for _, n := range s.nodes[fe.RegionOverlay] {
		if ov, ok := n.Node.(fe.Overlay); ok && !ov.NonCapturing {
			return true
		}
	}
	return false
}

func (s *dshSession) hasActiveSelectorOrSettingsLocked() bool {
	for _, n := range s.nodes[fe.RegionDock] {
		switch n.Node.(type) {
		case fe.Selector, fe.Settings:
			return true
		}
	}
	return false
}

func (s *dshSession) Suspend() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.suspended {
		return
	}
	s.suspended = true
	if s.spinRunning {
		close(s.spinStopCh)
		s.spinStopCh = nil
		s.spinRunning = false
	}
	s.leaveAltScreenLocked()
}

func (s *dshSession) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || !s.suspended {
		return
	}
	s.suspended = false
	s.lastPaint = ""
	s.refreshSizeLocked()
	s.enterAltScreenLocked()
	s.syncSpinnerLocked()
	s.paintLocked()
}

func (s *dshSession) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return nil
	}
	s.closed = true
	s.stopOnce.Do(func() {
		close(s.stopCh)
	})
	if s.spinRunning {
		close(s.spinStopCh)
		s.spinStopCh = nil
		s.spinRunning = false
	}
	s.leaveAltScreenLocked()
	return nil
}
