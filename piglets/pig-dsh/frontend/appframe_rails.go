package frontend

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

const (
	appFrameThreeColMinCols = 112
	appFrameTwoColMinCols   = 86

	leftRailTabSessions = 0
	leftRailTabPlugins  = 1
)

func leftRailWidth(cols int, bothOpen bool) int {
	if bothOpen {
		w := 28
		if cols < 126 {
			w = 24
		}
		return w
	}
	maxW := min(36, cols-48)
	w := 30
	if w > maxW {
		w = maxW
	}
	if w < 24 {
		w = 24
	}
	return w
}

func rightRailWidth(cols int, bothOpen bool) int {
	if bothOpen {
		w := 30
		if cols < 126 {
			w = 26
		}
		return w
	}
	maxW := min(38, cols-48)
	w := 32
	if w > maxW {
		w = maxW
	}
	if w < 24 {
		w = 24
	}
	return w
}

func (s *dshSession) handleLeftRailInputLocked(data string) (handled bool, sendCmd string, sendFn func(string)) {
	if tui.MatchesKey(data, tui.Key.Ctrl("c")) || tui.MatchesKey(data, tui.Key.Ctrl("d")) {
		return false, "", nil
	}

	switch {
	case isEscapeKey(data), isRightKey(data):
		s.railOpen = false
		s.paintLocked()
		return true, "", nil

	case isTabKey(data), isShiftTabKey(data):
		if s.leftRailTab == leftRailTabSessions {
			s.leftRailTab = leftRailTabPlugins
		} else {
			s.leftRailTab = leftRailTabSessions
		}
		s.leftRailSelected = 0
		s.paintLocked()
		return true, "", nil

	case isUpKey(data), isRuneKey(data, "k"):
		if s.leftRailSelected > 0 {
			s.leftRailSelected--
			s.paintLocked()
		}
		return true, "", nil

	case isDownKey(data), isRuneKey(data, "j"):
		count := s.leftRailItemCountLocked()
		if count > 0 && s.leftRailSelected < count-1 {
			s.leftRailSelected++
			s.paintLocked()
		}
		return true, "", nil

	case isEnterKey(data):
		if s.leftRailTab == leftRailTabSessions && len(s.state.Sessions) > 0 {
			idx := s.leftRailSelected
			if idx < 0 {
				idx = 0
			}
			if idx >= len(s.state.Sessions) {
				idx = len(s.state.Sessions) - 1
			}
			sess := s.state.Sessions[idx]
			if strings.TrimSpace(sess.ID) != "" && s.env.Send != nil {
				s.railOpen = false
				s.paintLocked()
				return true, "/takeover " + sess.ID, s.env.Send
			}
		}
		return true, "", nil
	}
	return false, "", nil
}

func (s *dshSession) handleRightRailInputLocked(data string) (handled bool) {
	if tui.MatchesKey(data, tui.Key.Ctrl("c")) || tui.MatchesKey(data, tui.Key.Ctrl("d")) {
		return false
	}
	switch {
	case isEscapeKey(data), isLeftKey(data):
		s.dockOpen = false
		s.paintLocked()
		return true
	}
	return false
}

func (s *dshSession) leftRailItemCountLocked() int {
	if s.leftRailTab == leftRailTabPlugins {
		return len(s.state.Plugins)
	}
	return len(s.state.Sessions)
}

func (s *dshSession) renderLeftRailLocked(width, budget int) []string {
	pal := s.paletteLocked()
	var lines []string

	lines = append(lines, s.style(ansiBold+pal.fgDSHBlue, " SESSIONS & PLUGINS"))

	// Tab strip: Sessions | Plugins
	sessLabel := fmt.Sprintf("Sessions(%d)", len(s.state.Sessions))
	plugLabel := fmt.Sprintf("Plugins(%d)", s.state.PluginsCount)
	var tabRow string
	if s.leftRailTab == leftRailTabSessions {
		if s.noColor {
			tabRow = " [" + sessLabel + "]  " + plugLabel
		} else {
			tabRow = " " + s.style(pal.bgSel+pal.fgSel, " "+sessLabel+" ") + " " + s.style(pal.fgMuted, plugLabel)
		}
	} else {
		if s.noColor {
			tabRow = " " + sessLabel + "  [" + plugLabel + "]"
		} else {
			tabRow = " " + s.style(pal.fgMuted, sessLabel) + " " + s.style(pal.bgSel+pal.fgSel, " "+plugLabel+" ")
		}
	}
	lines = append(lines, clampVisualWidth(tabRow, width))
	lines = append(lines, s.style(pal.fgBorder, " "+strings.Repeat("─", max(4, width-2))))

	bodyBudget := max(1, budget-5)

	if s.leftRailTab == leftRailTabSessions {
		if len(s.state.Sessions) == 0 {
			lines = append(lines, s.style(pal.fgMuted, " (no sessions discovered)"))
			lines = append(lines, s.style(pal.fgMuted, " Use /takeover <id>"))
		} else {
			sel := s.leftRailSelected
			if sel < 0 {
				sel = 0
			}
			if sel >= len(s.state.Sessions) {
				sel = len(s.state.Sessions) - 1
			}
			start := 0
			if sel >= bodyBudget {
				start = sel - bodyBudget + 1
			}
			end := min(len(s.state.Sessions), start+bodyBudget)
			for i := start; i < end; i++ {
				sess := s.state.Sessions[i]
				mark := "  "
				if sess.Active {
					mark = "● "
				}
				if i == sel {
					mark = "▸ "
				}
				title := nonEmpty(sess.Title, sess.ID)
				raw := fmt.Sprintf("%s[%s] %s", mark, nonEmpty(sess.Source, "dsh"), title)
				clamped := clampVisualWidth(raw, width)
				if i == sel && !s.noColor {
					lines = append(lines, pal.bgSel+pal.fgSel+padVisualWidth(clamped, width)+ansiReset)
				} else if sess.Active {
					lines = append(lines, s.style(pal.fgDSHBlue, clamped))
				} else {
					lines = append(lines, s.style(pal.fgPrimary, clamped))
				}
			}
		}
	} else {
		if len(s.state.Plugins) == 0 {
			lines = append(lines, s.style(pal.fgMuted, " (default Cordis base)"))
		} else {
			sel := s.leftRailSelected
			if sel < 0 {
				sel = 0
			}
			if sel >= len(s.state.Plugins) {
				sel = len(s.state.Plugins) - 1
			}
			start := 0
			if sel >= bodyBudget {
				start = sel - bodyBudget + 1
			}
			end := min(len(s.state.Plugins), start+bodyBudget)
			for i := start; i < end; i++ {
				p := s.state.Plugins[i]
				dot := "●"
				dotColor := pal.fgSuccess
				if !p.Enabled {
					dot = "○"
					dotColor = pal.fgMuted
				}
				prefix := " "
				if i == sel {
					prefix = "▸"
				}
				plain := fmt.Sprintf("%s %s %s", prefix, dot, p.ID)
				if i == sel && !s.noColor {
					lines = append(lines, pal.bgSel+pal.fgSel+padVisualWidth(clampVisualWidth(plain, width), width)+ansiReset)
				} else {
					row := prefix + " " + s.style(dotColor, dot) + " " + s.style(pal.fgPrimary, p.ID)
					lines = append(lines, clampVisualWidth(row, width))
				}
			}
		}
	}

	if len(lines) > budget-2 {
		lines = lines[:budget-2]
	}
	for len(lines) < budget-2 {
		lines = append(lines, "")
	}
	lines = append(lines, s.style(pal.fgBorder, " "+strings.Repeat("─", max(4, width-2))))
	hint := " Tab:switch · Enter:takeover · Esc"
	if s.leftRailTab == leftRailTabPlugins {
		hint = " Tab:sessions · ↑/↓ · Esc/→"
	}
	lines = append(lines, s.style(pal.fgMuted, clampVisualWidth(hint, width)))
	return lines
}

func (s *dshSession) renderDockKitRailLocked(width, budget int) []string {
	pal := s.paletteLocked()
	var lines []string

	lines = append(lines, s.style(ansiBold+pal.fgDSHBlue, " DOCKKIT"))
	lines = append(lines, s.style(pal.fgBorder, " "+strings.Repeat("─", max(4, width-2))))

	// 1. Active GoalBar details
	lines = append(lines, s.style(ansiBold+pal.fgCyan, " GoalBar"))
	obj := strings.TrimSpace(s.state.Goal.Objective)
	if obj == "" {
		lines = append(lines, s.style(pal.fgMuted, "  (no active goal)"))
	} else {
		status := nonEmpty(s.state.Goal.Status, "active")
		stColor := pal.fgSuccess
		if status == "paused" {
			stColor = pal.fgWarning
		}
		lines = append(lines, "  "+s.style(ansiBold+stColor, "["+status+"]"))
		for _, wl := range wrapPlainLines(obj, max(8, width-3)) {
			lines = append(lines, s.style(pal.fgPrimary, "  "+wl))
		}
		if ts := strings.TrimSpace(s.state.Goal.UpdatedAt); ts != "" {
			lines = append(lines, s.style(pal.fgMuted, "  "+clampVisualWidth(ts, width-3)))
		}
	}

	lines = append(lines, "")

	// 2. Background Jobs
	lines = append(lines, s.style(ansiBold+pal.fgCyan, " Background Jobs"))
	jobSummary := fmt.Sprintf("  active: %d / total: %d", s.state.ActiveJobs, s.state.TotalJobs)
	if s.state.ActiveJobs > 0 {
		lines = append(lines, s.style(pal.fgSuccess, jobSummary))
	} else {
		lines = append(lines, s.style(pal.fgMuted, jobSummary))
	}

	lines = append(lines, "")

	// 3. Active Preset & Permission
	lines = append(lines, s.style(ansiBold+pal.fgCyan, " Agent Preset"))
	preset := nonEmpty(s.state.Preset, "standard")
	lines = append(lines, "  "+s.style(ansiBold+pal.fgPrimary, preset)+" "+s.style(pal.fgMuted, "(standard|ptc|minimal|cordis)"))
	lines = append(lines, "  "+s.style(s.permissionColorLocked(pal), s.permissionBadgeTextLocked()))
	if s.state.PlanMode && strings.TrimSpace(s.state.PlanFocus) != "" {
		lines = append(lines, s.style(pal.fgPlan, "  focus: "+clampVisualWidth(s.state.PlanFocus, max(6, width-9))))
	}

	lines = append(lines, "")

	// 4. Workspace Files
	lines = append(lines, s.style(ansiBold+pal.fgCyan, " Workspace Files"))
	cwd := s.effectiveCwdLocked()
	wsFiles := listWorkspaceFiles(cwd, 8)
	if len(wsFiles) == 0 {
		lines = append(lines, s.style(pal.fgMuted, "  (empty / unavailable)"))
	} else {
		for _, f := range wsFiles {
			lines = append(lines, s.style(pal.fgSubtle, clampVisualWidth("  "+f, width)))
		}
	}

	if len(lines) > budget-2 {
		lines = lines[:budget-2]
	}
	for len(lines) < budget-2 {
		lines = append(lines, "")
	}
	lines = append(lines, s.style(pal.fgBorder, " "+strings.Repeat("─", max(4, width-2))))
	lines = append(lines, s.style(pal.fgMuted, clampVisualWidth(" Esc/← close · Ctrl+X d", width)))
	return lines
}

func listWorkspaceFiles(cwd string, limit int) []string {
	dir := strings.TrimSpace(cwd)
	if dir == "" {
		return nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) > limit {
		extra := len(names) - limit
		names = append(names[:limit], fmt.Sprintf("… +%d more", extra))
	}
	return names
}

func (s *dshSession) effectiveCwdLocked() string {
	if strings.TrimSpace(s.state.Cwd) != "" {
		return strings.TrimSpace(s.state.Cwd)
	}
	if s.lastFooter != nil && strings.TrimSpace(s.lastFooter.Cwd) != "" {
		return strings.TrimSpace(s.lastFooter.Cwd)
	}
	if wd, err := os.Getwd(); err == nil {
		return filepath.Clean(wd)
	}
	return ""
}
