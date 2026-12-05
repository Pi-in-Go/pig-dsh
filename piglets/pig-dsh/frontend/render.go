package frontend

import (
	"fmt"
	"io"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

const (
	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
	fgBorder  = "\x1b[38;5;240m"
	fgMuted   = "\x1b[38;2;148;163;184m"
	fgPrimary = "\x1b[38;5;255m"
	fgDSHBlue = "\x1b[38;2;77;107;254m"  // DeepSeek brand indigo-blue
	fgCyan    = "\x1b[38;2;56;189;248m"  // Preset pill accent
	fgSuccess = "\x1b[38;2;74;222;128m"  // workspace-write / active goal
	fgWarning = "\x1b[38;2;251;191;36m"  // read-only / paused goal
	fgPlan    = "\x1b[38;2;192;132;252m" // Plan mode violet
	fgDanger  = "\x1b[38;2;248;113;113m" // danger-full-access red
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

func (s *dshSession) style(code, text string) string {
	if s.noColor || code == "" {
		return text
	}
	return code + text + ansiReset
}

func (s *dshSession) permissionColorLocked() string {
	if s.state.PlanMode {
		return fgPlan
	}
	switch s.state.Permission {
	case "read-only":
		return fgWarning
	case "danger-full-access":
		return fgDanger
	default:
		return fgSuccess
	}
}

func (s *dshSession) permissionBadgeTextLocked() string {
	perm := nonEmpty(s.state.Permission, "workspace-write")
	if s.state.PlanMode {
		return "[PLAN:" + perm + "]"
	}
	return "[" + perm + "]"
}

func (s *dshSession) paintLocked() {
	if s.out == nil || s.closed || s.suspended {
		return
	}
	cols := s.cols
	rows := s.rows
	if cols < minRenderCols {
		cols = minRenderCols
	}
	if rows < minRenderRows {
		rows = minRenderRows
	}

	frame := s.renderScreenLocked(cols, rows)
	if frame == s.lastPaint {
		return
	}
	s.lastPaint = frame
	_, _ = io.WriteString(s.out, frame)
}

func (s *dshSession) renderScreenLocked(cols, rows int) string {
	dockLines := s.renderDockLocked(cols)
	if len(dockLines) > rows-2 {
		dockLines = dockLines[len(dockLines)-(rows-2):]
	}

	mainBudget := rows - len(dockLines)
	if mainBudget < 1 {
		mainBudget = 1
	}

	showRail := s.railOpen && cols >= 84
	var visibleMain []string
	if showRail {
		railWidth := 28
		if cols < 100 {
			railWidth = 24
		}
		centerWidth := cols - railWidth - 1
		if centerWidth < 24 {
			showRail = false
		} else {
			railLines := s.renderRailLocked(railWidth, mainBudget)
			centerLines := s.renderCenterRegionLocked(centerWidth, mainBudget)
			sep := s.style(fgBorder, "│")
			visibleMain = make([]string, mainBudget)
			for i := range mainBudget {
				left := ""
				if i < len(railLines) {
					left = railLines[i]
				}
				right := ""
				if i < len(centerLines) {
					right = centerLines[i]
				}
				visibleMain[i] = padVisualWidth(left, railWidth) + sep + right
			}
		}
	}
	if !showRail {
		visibleMain = s.renderCenterRegionLocked(cols, mainBudget)
	}

	screen := make([]string, 0, rows)
	screen = append(screen, visibleMain...)
	for len(screen) < mainBudget {
		screen = append(screen, "")
	}
	screen = append(screen, dockLines...)
	if len(screen) > rows {
		screen = screen[:rows]
	}

	if ovLines := s.renderActiveOverlayLocked(cols, rows); len(ovLines) > 0 {
		startRow := max(0, (rows-len(ovLines))/2)
		for i, line := range ovLines {
			r := startRow + i
			if r >= 0 && r < len(screen) {
				screen[r] = line
			}
		}
	}

	var b strings.Builder
	b.WriteString("\x1b[H")
	for i := range rows {
		line := ""
		if i < len(screen) {
			line = clampVisualWidth(screen[i], cols)
		}
		if s.noColor {
			line = tui.StripTerminalSequences(line)
		}
		b.WriteString(line)
		b.WriteString("\x1b[K")
		if i < rows-1 {
			b.WriteString("\r\n")
		}
	}
	return b.String()
}

func (s *dshSession) renderCenterRegionLocked(cols, budget int) []string {
	bodyLines := s.renderHeaderLocked(cols)
	if goalLine := s.renderGoalBannerLocked(cols); goalLine != "" {
		bodyLines = append(bodyLines, goalLine)
	}
	bodyLines = append(bodyLines, s.renderTranscriptLocked(cols)...)

	maxScroll := max(0, len(bodyLines)-budget)
	if s.scrollOffset > maxScroll {
		s.scrollOffset = maxScroll
	}
	end := len(bodyLines) - s.scrollOffset
	start := end - budget
	if start < 0 {
		start = 0
	}
	out := make([]string, 0, budget)
	out = append(out, bodyLines[start:end]...)
	for len(out) < budget {
		out = append(out, "")
	}
	return out
}

func (s *dshSession) renderRailLocked(width, budget int) []string {
	var lines []string
	lines = append(lines, s.style(ansiBold+fgDSHBlue, " SESSIONS & PLUGINS"))
	lines = append(lines, s.style(fgBorder, " "+strings.Repeat("─", max(4, width-2))))

	lines = append(lines, s.style(fgCyan, fmt.Sprintf(" Sessions (%d)", len(s.state.Sessions))))
	if len(s.state.Sessions) == 0 {
		lines = append(lines, s.style(fgMuted, "  (none yet)"))
	} else {
		limit := min(len(s.state.Sessions), 6)
		for i := range limit {
			sess := s.state.Sessions[i]
			mark := "  "
			if sess.Active {
				mark = "▸ "
			}
			label := fmt.Sprintf("%s[%s] %s", mark, sess.Source, nonEmpty(sess.Title, sess.ID))
			lines = append(lines, clampVisualWidth(label, width))
		}
	}

	lines = append(lines, "")
	lines = append(lines, s.style(fgCyan, fmt.Sprintf(" Cordis Plugins (%d)", s.state.PluginsCount)))
	if len(s.state.Plugins) == 0 {
		lines = append(lines, s.style(fgMuted, "  (default base)"))
	} else {
		limit := min(len(s.state.Plugins), 8)
		for i := range limit {
			p := s.state.Plugins[i]
			dot := "●"
			if !p.Enabled {
				dot = "○"
			}
			lines = append(lines, clampVisualWidth(fmt.Sprintf("  %s %s", dot, p.ID), width))
		}
	}

	if len(lines) > budget {
		lines = lines[:budget]
	}
	for len(lines) < budget {
		lines = append(lines, "")
	}
	return lines
}

func (s *dshSession) renderHeaderLocked(cols int) []string {
	inner := cols - 3
	if inner < 8 {
		inner = 8
	}
	topBorder := s.style(fgBorder, "╭"+strings.Repeat("─", inner)+"╮")
	botBorder := s.style(fgBorder, "╰"+strings.Repeat("─", inner)+"╯")

	titlePlain := ">_ PiG-DSH v" + nonEmpty(s.state.Version, "0.1.0")
	permBadge := s.permissionBadgeTextLocked()
	presetPill := "preset:" + nonEmpty(s.state.Preset, "standard")
	pluginsBadge := fmt.Sprintf("plugins:%d", s.state.PluginsCount)

	row1Plain := fmt.Sprintf(" %s  %s  %s  %s ", titlePlain, permBadge, presetPill, pluginsBadge)
	var row1Styled string
	if s.noColor {
		row1Styled = row1Plain
	} else {
		row1Styled = " " +
			s.style(ansiBold+fgDSHBlue, titlePlain) + "  " +
			s.style(ansiBold+s.permissionColorLocked(), permBadge) + "  " +
			s.style(fgCyan, presetPill) + "  " +
			s.style(fgMuted, pluginsBadge) + " "
	}

	model := nonEmpty(s.state.Model, "default")
	if s.lastFooter != nil && strings.TrimSpace(s.lastFooter.Model) != "" {
		model = strings.TrimSpace(s.lastFooter.Model)
	}
	cwd := s.state.Cwd
	if cwd == "" && s.lastFooter != nil {
		cwd = s.lastFooter.Cwd
	}
	branchPart := ""
	if s.state.GitBranch != "" {
		dirty := ""
		if s.state.GitDirty {
			dirty = "*"
		}
		branchPart = " (" + s.state.GitBranch + dirty + ")"
	}
	row2Text := fmt.Sprintf(" profile:%s · model:%s · %s%s · ← rail ",
		nonEmpty(s.state.ProfileName, "web"), model, shortPath(cwd), branchPart)
	row2Styled := s.style(fgMuted, row2Text)

	return []string{
		topBorder,
		s.boxRow(row1Styled, inner),
		s.boxRow(row2Styled, inner),
		botBorder,
	}
}

func (s *dshSession) renderGoalBannerLocked(cols int) string {
	obj := strings.TrimSpace(s.state.Goal.Objective)
	if obj == "" {
		return ""
	}
	status := nonEmpty(s.state.Goal.Status, "active")
	badge := "GOAL [" + status + "]"
	color := fgSuccess
	if status == "paused" {
		color = fgWarning
	}
	if s.noColor {
		return clampVisualWidth(fmt.Sprintf(" %s: %s", badge, obj), cols)
	}
	return clampVisualWidth(" "+s.style(ansiBold+color, badge)+": "+s.style(fgPrimary, obj), cols)
}

func (s *dshSession) boxRow(content string, inner int) string {
	clamped := clampVisualWidth(content, inner)
	vis := tui.VisibleWidth(clamped)
	pad := max(0, inner-vis)
	left := s.style(fgBorder, "│")
	right := s.style(fgBorder, "│")
	return left + clamped + strings.Repeat(" ", pad) + right
}

func (s *dshSession) renderTranscriptLocked(cols int) []string {
	var out []string
	for _, n := range s.nodes[fe.RegionMain] {
		switch v := n.Node.(type) {
		case fe.MarkdownText:
			txt := strings.TrimSpace(v.Text)
			if txt == "" {
				continue
			}
			for _, line := range wrapPlainLines(txt, max(10, cols-2)) {
				out = append(out, " "+line)
			}
			out = append(out, "")
		case fe.ToolCard:
			header := fmt.Sprintf("● %s", v.Name)
			if s.noColor {
				out = append(out, header)
			} else {
				out = append(out, s.style(fgDSHBlue, header))
			}
		case fe.Toast:
			msg := strings.TrimSpace(tui.StripTerminalSequences(v.Text))
			if msg == "" && len(v.Lines) > 0 {
				msg = strings.TrimSpace(tui.StripTerminalSequences(strings.Join(v.Lines, " ")))
			}
			if msg != "" {
				out = append(out, s.style(fgMuted, "  "+msg))
			}
		case fe.Lines:
			joined := strings.TrimSpace(tui.StripTerminalSequences(strings.Join(v.Lines, "\n")))
			if joined == "" || strings.Contains(joined, dshStatePrefix) {
				continue
			}
			if strings.Contains(joined, "[Context]") || strings.Contains(joined, "[Extensions]") {
				continue
			}
			for _, l := range v.Lines {
				plain := tui.StripTerminalSequences(l)
				if strings.TrimSpace(plain) == "" {
					continue
				}
				out = append(out, " "+plain)
			}
		}
	}
	return out
}

func (s *dshSession) renderDockLocked(cols int) []string {
	var lines []string

	if s.hasWorkingLocked() {
		spin := spinnerFrames[s.spinnerTick%len(spinnerFrames)]
		lines = append(lines, s.style(fgDSHBlue, fmt.Sprintf(" %s PiG-DSH working…", spin)))
	}

	for _, n := range s.nodes[fe.RegionDock] {
		switch v := n.Node.(type) {
		case fe.Selector:
			lines = append(lines, s.style(ansiBold+fgDSHBlue, " "+v.Title))
			if strings.TrimSpace(v.Confirm) != "" {
				lines = append(lines, s.style(fgWarning, "  "+strings.TrimSpace(v.Confirm)))
			}
			limit := min(len(v.Items), 6)
			for i := range limit {
				prefix := "   "
				if v.Items[i].ID == v.Selected {
					prefix = " ▸ "
				}
				row := prefix + v.Items[i].Label
				if strings.TrimSpace(v.Items[i].Detail) != "" {
					row += " — " + strings.TrimSpace(v.Items[i].Detail)
				}
				lines = append(lines, row)
			}
		}
	}

	inner := cols - 3
	if inner < 8 {
		inner = 8
	}
	promptText := "Ask PiG-DSH anything (Shift+Tab cycles /permission, ← toggles rail)"
	if s.lastEditor != nil && strings.TrimSpace(s.lastEditor.Text) != "" {
		promptText = firstVisualLine(s.lastEditor.Text)
	}
	composerBody := " › " + promptText
	if !s.noColor {
		if s.lastEditor == nil || strings.TrimSpace(s.lastEditor.Text) == "" {
			composerBody = " " + s.style(fgDSHBlue, "›") + " " + s.style(fgMuted, promptText)
		} else {
			composerBody = " " + s.style(fgDSHBlue, "›") + " " + s.style(fgPrimary, promptText)
		}
	}

	lines = append(lines,
		s.style(fgBorder, "╭"+strings.Repeat("─", inner)+"╮"),
		s.boxRow(composerBody, inner),
		s.style(fgBorder, "╰"+strings.Repeat("─", inner)+"╯"),
	)

	permBadge := s.permissionBadgeTextLocked()
	presetPill := "preset:" + nonEmpty(s.state.Preset, "standard")
	planPart := ""
	if s.state.PlanMode {
		planPart = " · plan:ON"
	}
	statusText := fmt.Sprintf(" %s Shift+Tab · %s%s · jobs:%d · plugins:%d",
		permBadge, presetPill, planPart, s.state.ActiveJobs, s.state.PluginsCount)
	if !s.noColor {
		statusText = " " +
			s.style(ansiBold+s.permissionColorLocked(), permBadge) + " " +
			s.style(fgMuted, "Shift+Tab") + " · " +
			s.style(fgCyan, presetPill)
		if s.state.PlanMode {
			statusText += " · " + s.style(ansiBold+fgPlan, "plan:ON")
		}
		statusText += " · " + s.style(fgMuted, fmt.Sprintf("jobs:%d · plugins:%d", s.state.ActiveJobs, s.state.PluginsCount))
	}
	lines = append(lines, clampVisualWidth(statusText, cols))

	return lines
}

func (s *dshSession) renderActiveOverlayLocked(cols, rows int) []string {
	if len(s.overlayOrder) == 0 {
		return nil
	}
	topID := s.overlayOrder[len(s.overlayOrder)-1]
	ov, ok := s.overlayCache[topID]
	if !ok || len(ov.Lines) == 0 {
		return nil
	}
	maxH := max(3, rows-4)
	lines := ov.Lines
	if len(lines) > maxH {
		lines = lines[:maxH]
	}
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		out = append(out, clampVisualWidth(l, cols))
	}
	return out
}

func clampVisualWidth(line string, maxCols int) string {
	if maxCols <= 0 {
		return ""
	}
	if tui.VisibleWidth(line) <= maxCols {
		return line
	}
	plain := tui.StripTerminalSequences(line)
	r := []rune(plain)
	if len(r) <= maxCols {
		return plain
	}
	if maxCols <= 1 {
		return string(r[:maxCols])
	}
	return string(r[:maxCols-1]) + "…"
}

func padVisualWidth(line string, width int) string {
	clamped := clampVisualWidth(line, width)
	vis := tui.VisibleWidth(clamped)
	if vis >= width {
		return clamped
	}
	return clamped + strings.Repeat(" ", width-vis)
}

func wrapPlainLines(text string, width int) []string {
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		if len([]rune(raw)) <= width {
			out = append(out, raw)
			continue
		}
		r := []rune(raw)
		for len(r) > width {
			out = append(out, string(r[:width]))
			r = r[width:]
		}
		if len(r) > 0 {
			out = append(out, string(r))
		}
	}
	return out
}

func firstVisualLine(s string) string {
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		return s[:idx]
	}
	return s
}

func nonEmpty(v, fallback string) string {
	if strings.TrimSpace(v) != "" {
		return strings.TrimSpace(v)
	}
	return fallback
}

func shortPath(p string) string {
	if p == "" {
		return "."
	}
	parts := strings.Split(strings.TrimRight(p, "/\\"), "/")
	if len(parts) <= 2 {
		return p
	}
	return "…/" + strings.Join(parts[len(parts)-2:], "/")
}
