package frontend

import (
	"fmt"
	"io"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

const (
	ansiReset = "\x1b[0m"
	ansiBold  = "\x1b[1m"
	ansiDim   = "\x1b[2m"

	// Default dark-theme SGR tokens.
	fgBorderDark   = "\x1b[38;5;240m"
	fgMutedDark    = "\x1b[38;2;148;163;184m"
	fgSubtleDark   = "\x1b[38;5;250m"
	fgPrimaryDark  = "\x1b[38;5;255m"
	fgDSHBlueDark  = "\x1b[38;2;77;107;254m"  // DeepSeek brand indigo-blue
	fgCyanDark     = "\x1b[38;2;56;189;248m"  // Preset pill accent
	fgSuccessDark  = "\x1b[38;2;74;222;128m"  // workspace-write / active goal
	fgWarningDark  = "\x1b[38;2;251;191;36m"  // read-only / paused goal
	fgPlanDark     = "\x1b[38;2;192;132;252m" // Plan mode violet
	fgDangerDark   = "\x1b[38;2;248;113;113m" // danger-full-access red
	fgDiffAddDark  = "\x1b[38;5;42m"
	fgDiffDelDark  = "\x1b[38;5;203m"
	fgDiffHunkDark = "\x1b[38;5;75m"
	bgDrawerDark   = "\x1b[48;2;26;30;34m"
	bgSelDark      = "\x1b[48;2;77;107;254m"
	fgSelDark      = "\x1b[38;2;255;255;255;1m"
	bgDiffAddDark  = "\x1b[48;2;33;58;43m"    // #213A2B
	bgDiffDelDark  = "\x1b[48;2;74;34;29m"    // #4A221D
	bgDiffAddLight = "\x1b[48;2;218;251;225m" // #DAFBE1
	bgDiffDelLight = "\x1b[48;2;255;235;233m" // #FFEBE9
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

type themePalette struct {
	isDark      bool
	termBg      rgbColor
	fgBorder    string
	fgMuted     string
	fgSubtle    string
	fgPrimary   string
	fgDSHBlue   string
	fgCyan      string
	fgSuccess   string
	fgWarning   string
	fgPlan      string
	fgDanger    string
	fgDiffAdd   string
	fgDiffDel   string
	fgDiffHunk  string
	bgDrawer    string
	bgSel       string
	fgSel       string
	bgDiffAdd   string
	bgDiffDel   string
	fgWatermark string
}

func (s *dshSession) paletteLocked() themePalette {
	isDark := true
	hasPageBg := false
	var pageBg rgbColor
	if s.theme != nil {
		isDark = s.theme.Dark
		if raw, ok := s.theme.Colors["pageBg"]; ok {
			if parsed, valid := parseHexRGB(raw); valid {
				pageBg = parsed
				hasPageBg = true
			}
		}
	}

	if isDark {
		termBg := rgbColor{16, 18, 22}
		drawerBg := bgDrawerDark
		if hasPageBg {
			termBg = pageBg
			drawerBg = blendRGB(termBg, rgbColor{255, 255, 255}, 0.08).bgSGR()
		}
		wmColor := blendRGB(termBg, rgbColor{210, 221, 235}, 0.18).fgSGR()
		return themePalette{
			isDark:      true,
			termBg:      termBg,
			fgBorder:    fgBorderDark,
			fgMuted:     fgMutedDark,
			fgSubtle:    fgSubtleDark,
			fgPrimary:   fgPrimaryDark,
			fgDSHBlue:   fgDSHBlueDark,
			fgCyan:      fgCyanDark,
			fgSuccess:   fgSuccessDark,
			fgWarning:   fgWarningDark,
			fgPlan:      fgPlanDark,
			fgDanger:    fgDangerDark,
			fgDiffAdd:   fgDiffAddDark,
			fgDiffDel:   fgDiffDelDark,
			fgDiffHunk:  fgDiffHunkDark,
			bgDrawer:    drawerBg,
			bgSel:       bgSelDark,
			fgSel:       fgSelDark,
			bgDiffAdd:   bgDiffAddDark,
			bgDiffDel:   bgDiffDelDark,
			fgWatermark: wmColor,
		}
	}

	termBg := rgbColor{252, 253, 255}
	drawerRGB := rgbColor{236, 239, 244}
	if hasPageBg {
		termBg = pageBg
		drawerRGB = blendRGB(termBg, rgbColor{0, 0, 0}, 0.06)
	}
	wmColor := blendRGB(termBg, rgbColor{40, 56, 78}, 0.18).fgSGR()
	return themePalette{
		isDark:      false,
		termBg:      termBg,
		fgBorder:    "\x1b[38;2;186;194;204m",
		fgMuted:     "\x1b[38;2;100;110;122m",
		fgSubtle:    "\x1b[38;2;64;72;82m",
		fgPrimary:   "\x1b[38;2;24;30;38m",
		fgDSHBlue:   "\x1b[38;2;45;72;210m",
		fgCyan:      "\x1b[38;2;14;116;144m",
		fgSuccess:   "\x1b[38;2;22;128;61m",
		fgWarning:   "\x1b[38;2;161;98;7m",
		fgPlan:      "\x1b[38;2;126;34;206m",
		fgDanger:    "\x1b[38;2;185;28;28m",
		fgDiffAdd:   "\x1b[38;2;22;128;61m",
		fgDiffDel:   "\x1b[38;2;185;28;28m",
		fgDiffHunk:  "\x1b[38;2;29;78;216m",
		bgDrawer:    drawerRGB.bgSGR(),
		bgSel:       "\x1b[48;2;164;205;251m",
		fgSel:       "\x1b[38;2;0;0;46;1m",
		bgDiffAdd:   bgDiffAddLight,
		bgDiffDel:   bgDiffDelLight,
		fgWatermark: wmColor,
	}
}

func (s *dshSession) style(code, text string) string {
	if s.noColor || code == "" {
		return text
	}
	return code + text + ansiReset
}

func (s *dshSession) permissionColorLocked(pal themePalette) string {
	if s.state.PlanMode {
		return pal.fgPlan
	}
	switch s.state.Permission {
	case "read-only":
		return pal.fgWarning
	case "danger-full-access":
		return pal.fgDanger
	case "auto":
		return pal.fgWarning
	default:
		return pal.fgSuccess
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
	pal := s.paletteLocked()
	dockLines := s.renderDockLocked(cols, rows)
	if len(dockLines) > rows-2 {
		dockLines = dockLines[len(dockLines)-(rows-2):]
	}

	mainBudget := rows - len(dockLines)
	if mainBudget < 1 {
		mainBudget = 1
	}

	visibleMain := s.renderAppFrameMainLocked(cols, rows, mainBudget, pal)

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

// renderAppFrameMainLocked implements the 3-column responsive AppFrame layout:
//   - cols >= 112: can show left rail, center conversation, and right DockKit rail simultaneously
//   - 86 <= cols < 112: shows whichever single rail is open (most recently opened if both) beside main
//   - cols < 86: fullscreen toggle (open rail fills the main viewport)
func (s *dshSession) renderAppFrameMainLocked(cols, rows, mainBudget int, pal themePalette) []string {
	wantLeft := s.railOpen
	wantRight := s.dockOpen

	if !wantLeft && !wantRight {
		return s.renderCenterRegionLocked(cols, rows, mainBudget)
	}

	// Below 86 cols: fullscreen toggle for whichever rail is active.
	if cols < appFrameTwoColMinCols {
		if wantLeft && (!wantRight || s.lastRailOpened == "left") {
			return s.renderLeftRailLocked(cols, mainBudget)
		}
		return s.renderDockKitRailLocked(cols, mainBudget)
	}

	// Between 86 and 111 cols: show at most one rail alongside center.
	if cols < appFrameThreeColMinCols && wantLeft && wantRight {
		if s.lastRailOpened == "right" {
			wantLeft = false
		} else {
			wantRight = false
		}
	}

	sep := s.style(pal.fgBorder, "│")

	if wantLeft && wantRight {
		lw := leftRailWidth(cols, true)
		rw := rightRailWidth(cols, true)
		cw := cols - lw - rw - 2
		if cw >= 28 {
			leftLines := s.renderLeftRailLocked(lw, mainBudget)
			centerLines := s.renderCenterRegionLocked(cw, rows, mainBudget)
			rightLines := s.renderDockKitRailLocked(rw, mainBudget)
			out := make([]string, mainBudget)
			for i := range mainBudget {
				l, c, r := "", "", ""
				if i < len(leftLines) {
					l = leftLines[i]
				}
				if i < len(centerLines) {
					c = centerLines[i]
				}
				if i < len(rightLines) {
					r = rightLines[i]
				}
				out[i] = padVisualWidth(l, lw) + sep + padVisualWidth(c, cw) + sep + padVisualWidth(r, rw)
			}
			return out
		}
		// Fallback to single rail if somehow too narrow.
		if s.lastRailOpened == "right" {
			wantLeft = false
		} else {
			wantRight = false
		}
	}

	if wantLeft {
		lw := leftRailWidth(cols, false)
		cw := cols - lw - 1
		if cw >= 24 {
			leftLines := s.renderLeftRailLocked(lw, mainBudget)
			centerLines := s.renderCenterRegionLocked(cw, rows, mainBudget)
			out := make([]string, mainBudget)
			for i := range mainBudget {
				l, c := "", ""
				if i < len(leftLines) {
					l = leftLines[i]
				}
				if i < len(centerLines) {
					c = centerLines[i]
				}
				out[i] = padVisualWidth(l, lw) + sep + c
			}
			return out
		}
	}

	if wantRight {
		rw := rightRailWidth(cols, false)
		cw := cols - rw - 1
		if cw >= 24 {
			centerLines := s.renderCenterRegionLocked(cw, rows, mainBudget)
			rightLines := s.renderDockKitRailLocked(rw, mainBudget)
			out := make([]string, mainBudget)
			for i := range mainBudget {
				c, r := "", ""
				if i < len(centerLines) {
					c = centerLines[i]
				}
				if i < len(rightLines) {
					r = rightLines[i]
				}
				out[i] = padVisualWidth(c, cw) + sep + padVisualWidth(r, rw)
			}
			return out
		}
	}

	return s.renderCenterRegionLocked(cols, rows, mainBudget)
}

func (s *dshSession) shouldShowWatermarkLocked(transcriptLines []string) bool {
	if len(transcriptLines) > 0 {
		return false
	}
	if s.lastEditor != nil && strings.TrimSpace(s.lastEditor.Text) != "" {
		return false
	}
	if s.hasWorkingLocked() {
		return false
	}
	return true
}

func (s *dshSession) renderCenterRegionLocked(cols, rows, budget int) []string {
	headerLines := s.renderHeaderLocked(cols)
	if goalLine := s.renderGoalBannerLocked(cols); goalLine != "" {
		headerLines = append(headerLines, goalLine)
	}
	transcriptLines := s.renderTranscriptLocked(cols)

	if s.shouldShowWatermarkLocked(transcriptLines) {
		out := make([]string, budget)
		for i := 0; i < len(headerLines) && i < budget; i++ {
			out[i] = headerLines[i]
		}
		if stageW, stageH, topRow, leftCol, ok := watermarkStageRect(cols, rows, len(headerLines), budget); ok {
			wmLines := s.renderWatermarkLines(stageW, stageH)
			pad := strings.Repeat(" ", leftCol)
			for i, wl := range wmLines {
				r := topRow + i
				if r >= len(headerLines) && r < budget && wl != "" {
					out[r] = pad + wl
				}
			}
		}
		return out
	}

	bodyLines := make([]string, 0, len(headerLines)+len(transcriptLines))
	bodyLines = append(bodyLines, headerLines...)
	bodyLines = append(bodyLines, transcriptLines...)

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

func (s *dshSession) renderHeaderLocked(cols int) []string {
	pal := s.paletteLocked()
	inner := cols - 3
	if inner < 8 {
		inner = 8
	}
	topBorder := s.style(pal.fgBorder, "╭"+strings.Repeat("─", inner)+"╮")
	botBorder := s.style(pal.fgBorder, "╰"+strings.Repeat("─", inner)+"╯")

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
			s.style(ansiBold+pal.fgDSHBlue, titlePlain) + "  " +
			s.style(ansiBold+s.permissionColorLocked(pal), permBadge) + "  " +
			s.style(pal.fgCyan, presetPill) + "  " +
			s.style(pal.fgMuted, pluginsBadge) + " "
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
	row2Text := fmt.Sprintf(" profile:%s · model:%s · %s%s · ← rail · → dock · ? keys ",
		nonEmpty(s.state.ProfileName, "web"), model, shortPath(cwd), branchPart)
	row2Styled := s.style(pal.fgMuted, row2Text)

	return []string{
		topBorder,
		s.boxRow(row1Styled, inner, pal),
		s.boxRow(row2Styled, inner, pal),
		botBorder,
	}
}

func (s *dshSession) renderGoalBannerLocked(cols int) string {
	obj := strings.TrimSpace(s.state.Goal.Objective)
	if obj == "" {
		return ""
	}
	pal := s.paletteLocked()
	status := nonEmpty(s.state.Goal.Status, "active")
	badge := "GOAL [" + status + "]"
	color := pal.fgSuccess
	if status == "paused" {
		color = pal.fgWarning
	}
	if s.noColor {
		return clampVisualWidth(fmt.Sprintf(" %s: %s", badge, obj), cols)
	}
	return clampVisualWidth(" "+s.style(ansiBold+color, badge)+": "+s.style(pal.fgPrimary, obj), cols)
}

func (s *dshSession) boxRow(content string, inner int, pal themePalette) string {
	clamped := clampVisualWidth(content, inner)
	vis := tui.VisibleWidth(clamped)
	pad := max(0, inner-vis)
	left := s.style(pal.fgBorder, "│")
	right := s.style(pal.fgBorder, "│")
	return left + clamped + strings.Repeat(" ", pad) + right
}

func (s *dshSession) renderTranscriptLocked(cols int) []string {
	pal := s.paletteLocked()
	var out []string
	for _, n := range s.nodes[fe.RegionMain] {
		switch v := n.Node.(type) {
		case fe.MarkdownText:
			txt := strings.TrimSpace(v.Text)
			if txt == "" {
				continue
			}
			for _, line := range wrapPlainLines(txt, max(10, cols-2)) {
				out = append(out, " "+s.style(pal.fgPrimary, line))
			}
			out = append(out, "")
		case fe.ToolCard:
			out = append(out, s.renderToolCardLocked(v, cols, pal)...)
		case fe.Toast:
			msg := strings.TrimSpace(tui.StripTerminalSequences(v.Text))
			if msg == "" && len(v.Lines) > 0 {
				msg = strings.TrimSpace(tui.StripTerminalSequences(strings.Join(v.Lines, " ")))
			}
			if msg != "" {
				out = append(out, s.style(pal.fgMuted, "  "+msg))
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

func (s *dshSession) renderToolCardLocked(card fe.ToolCard, cols int, pal themePalette) []string {
	bullet := s.style(pal.fgDSHBlue, "●")
	switch card.Status {
	case fe.ToolDone:
		bullet = s.style(pal.fgSuccess, "●")
	case fe.ToolError:
		bullet = s.style(pal.fgDanger, "●")
	case fe.ToolCancelled:
		bullet = s.style(pal.fgWarning, "●")
	case fe.ToolRunning, fe.ToolPending:
		bullet = s.style(pal.fgDSHBlue, spinnerFrames[s.spinnerTick%len(spinnerFrames)])
	}

	diffStats := ""
	if card.Diff != nil && strings.TrimSpace(card.Diff.Text) != "" {
		adds, dels := countDiffChanges(card.Diff.Text)
		diffStats = " " + s.style(pal.fgMuted, "(") +
			s.style(pal.fgDiffAdd, fmt.Sprintf("+%d", adds)) + " " +
			s.style(pal.fgDiffDel, fmt.Sprintf("-%d", dels)) +
			s.style(pal.fgMuted, ")")
	}

	expanded := card.Expanded || s.expandTools
	hint := ""
	if card.Output != "" || card.Diff != nil || len(card.Result) > 0 {
		if expanded {
			hint = s.style(pal.fgMuted, " [Ctrl+T collapse]")
		} else {
			hint = s.style(pal.fgMuted, " [Ctrl+T expand]")
		}
	}

	title := nonEmpty(card.Header, card.Name)
	header := fmt.Sprintf(" %s %s%s%s", bullet, s.style(ansiBold+pal.fgPrimary, title), diffStats, hint)
	out := []string{clampVisualWidth(header, cols)}

	avail := max(4, cols-5)
	if card.Diff != nil && strings.TrimSpace(card.Diff.Text) != "" {
		diffLines := strings.Split(strings.TrimRight(card.Diff.Text, "\n"), "\n")
		limit := len(diffLines)
		if !expanded && limit > 8 {
			limit = 8
		}
		for i := range limit {
			styled := s.styleDiffLine(diffLines[i], pal, avail)
			out = append(out, s.style(pal.fgBorder, "  │ ")+styled)
		}
		if !expanded && len(diffLines) > limit {
			out = append(out, s.style(pal.fgMuted, fmt.Sprintf("  └ … %d more diff lines (Ctrl+T)", len(diffLines)-limit)))
		}
		return out
	}

	bodyLines := card.Result
	if len(bodyLines) == 0 && strings.TrimSpace(card.Output) != "" {
		bodyLines = strings.Split(strings.TrimRight(card.Output, "\n"), "\n")
	}
	if len(bodyLines) == 0 {
		return out
	}
	limit := len(bodyLines)
	if !expanded && limit > 4 {
		limit = 4
	}
	for i := range limit {
		out = append(out, s.style(pal.fgBorder, "  │ ")+clampVisualWidth(bodyLines[i], avail))
	}
	if !expanded && len(bodyLines) > limit {
		out = append(out, s.style(pal.fgMuted, fmt.Sprintf("  └ … %d more lines (Ctrl+T)", len(bodyLines)-limit)))
	}
	return out
}

func (s *dshSession) styleDiffLine(line string, pal themePalette, avail int) string {
	trunc := clampVisualWidth(line, avail)
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
		return s.style(pal.fgMuted+ansiBold, trunc)
	case strings.HasPrefix(line, "@@"):
		return s.style(pal.fgDiffHunk, trunc)
	case strings.HasPrefix(line, "+"):
		if s.noColor {
			return trunc
		}
		return pal.bgDiffAdd + pal.fgDiffAdd + padVisualWidth(trunc, avail) + ansiReset
	case strings.HasPrefix(line, "-"):
		if s.noColor {
			return trunc
		}
		return pal.bgDiffDel + pal.fgDiffDel + padVisualWidth(trunc, avail) + ansiReset
	default:
		return s.style(pal.fgSubtle, trunc)
	}
}

func countDiffChanges(diffText string) (adds, dels int) {
	for _, line := range strings.Split(diffText, "\n") {
		switch {
		case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
			continue
		case strings.HasPrefix(line, "+"):
			adds++
		case strings.HasPrefix(line, "-"):
			dels++
		}
	}
	return adds, dels
}

func (s *dshSession) renderWorkingRowLocked(w fe.Working, cols int, pal themePalette) string {
	frames := w.Frames
	if len(frames) == 0 {
		frames = spinnerFrames
	}
	spin := frames[s.spinnerTick%len(frames)]
	msg := strings.TrimSpace(w.Message)
	if msg == "" {
		msg = "Working"
	}
	elapsedSec := 0
	if !w.StartedAt.IsZero() {
		if d := time.Since(w.StartedAt); d > 0 {
			elapsedSec = int(d.Seconds())
		}
	} else if !s.workingSince.IsZero() {
		if d := time.Since(s.workingSince); d > 0 {
			elapsedSec = int(d.Seconds())
		}
	}
	meta := fmt.Sprintf(" (%ds • esc to interrupt)", elapsedSec)
	if s.noColor {
		return clampVisualWidth(" "+spin+" "+msg+meta, cols)
	}
	row := " " + s.style(ansiBold+pal.fgDSHBlue, spin) + " " + s.style(pal.fgDSHBlue, msg) + s.style(ansiDim+pal.fgMuted, meta)
	return clampVisualWidth(row, cols)
}

func (s *dshSession) renderShortcutsDrawerLocked(cols, maxRows int, pal themePalette) []string {
	if maxRows < 3 {
		return nil
	}
	entries := [][2]string{
		{"Shift+Tab", "cycle permissions (/permission cycle)"},
		{"← / Ctrl+X a", "toggle Sessions & Plugins left rail"},
		{"→ / Ctrl+X d", "toggle DockKit right rail"},
		{"Ctrl+T / Ctrl+O", "expand / collapse tool cards"},
		{"PgUp / PgDn", "scroll conversation viewport"},
		{"?", "toggle this shortcuts drawer (Esc to close)"},
	}
	maxItems := max(1, maxRows-2)
	if len(entries) > maxItems {
		entries = entries[:maxItems]
	}
	out := make([]string, 0, len(entries)+2)
	out = append(out, s.renderDrawerRow(cols, pal.bgDrawer, ansiBold+pal.fgDSHBlue, "  Shortcuts", ansiDim+pal.fgMuted, "  (? or Esc to close)"))
	for _, e := range entries {
		keyCol := fmt.Sprintf("  %-18s", e[0])
		desc := clampVisualWidth(e[1], max(4, cols-tui.VisibleWidth(keyCol)-1))
		out = append(out, s.renderDrawerRow(cols, pal.bgDrawer, ansiBold+pal.fgPrimary, keyCol, pal.fgMuted, desc))
	}
	out = append(out, s.renderDrawerEmptyRow(cols, pal.bgDrawer))
	return out
}

func (s *dshSession) renderDrawerEmptyRow(cols int, bg string) string {
	if s.noColor || bg == "" {
		return ""
	}
	return bg + strings.Repeat(" ", cols) + ansiReset
}

func (s *dshSession) renderDrawerRow(cols int, bg, leadStyle, leadText, textStyle, text string) string {
	if s.noColor || bg == "" {
		return clampVisualWidth(leadText+text, cols)
	}
	var b strings.Builder
	b.WriteString(bg)
	if leadStyle != "" {
		b.WriteString(leadStyle)
	}
	b.WriteString(leadText)
	b.WriteString(ansiReset)
	b.WriteString(bg)
	if textStyle != "" {
		b.WriteString(textStyle)
	}
	b.WriteString(text)
	used := tui.VisibleWidth(leadText) + tui.VisibleWidth(text)
	if used < cols {
		b.WriteString(strings.Repeat(" ", cols-used))
	}
	b.WriteString(ansiReset)
	return b.String()
}

func (s *dshSession) renderDockLocked(cols, rows int) []string {
	pal := s.paletteLocked()
	var lines []string

	if s.shortcutsOpen && rows >= 12 {
		lines = append(lines, s.renderShortcutsDrawerLocked(cols, min(rows-6, 9), pal)...)
	}

	if w := s.activeWorkingLocked(); w != nil {
		lines = append(lines, s.renderWorkingRowLocked(*w, cols, pal))
	}

	for _, n := range s.nodes[fe.RegionDock] {
		switch v := n.Node.(type) {
		case fe.Selector:
			lines = append(lines, s.style(ansiBold+pal.fgDSHBlue, " "+v.Title))
			if strings.TrimSpace(v.Confirm) != "" {
				lines = append(lines, s.style(pal.fgWarning, "  "+strings.TrimSpace(v.Confirm)))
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
	promptText := "Ask PiG-DSH anything (Shift+Tab permissions · ← rail · → dock · ? keys)"
	if s.lastEditor != nil && strings.TrimSpace(s.lastEditor.Text) != "" {
		promptText = firstVisualLine(s.lastEditor.Text)
	}
	composerBody := " › " + promptText
	if !s.noColor {
		if s.lastEditor == nil || strings.TrimSpace(s.lastEditor.Text) == "" {
			composerBody = " " + s.style(pal.fgDSHBlue, "›") + " " + s.style(pal.fgMuted, promptText)
		} else {
			composerBody = " " + s.style(pal.fgDSHBlue, "›") + " " + s.style(pal.fgPrimary, promptText)
		}
	}

	lines = append(lines,
		s.style(pal.fgBorder, "╭"+strings.Repeat("─", inner)+"╮"),
		s.boxRow(composerBody, inner, pal),
		s.style(pal.fgBorder, "╰"+strings.Repeat("─", inner)+"╯"),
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
			s.style(ansiBold+s.permissionColorLocked(pal), permBadge) + " " +
			s.style(pal.fgMuted, "Shift+Tab") + " · " +
			s.style(pal.fgCyan, presetPill)
		if s.state.PlanMode {
			statusText += " · " + s.style(ansiBold+pal.fgPlan, "plan:ON")
		}
		statusText += " · " + s.style(pal.fgMuted, fmt.Sprintf("jobs:%d · plugins:%d", s.state.ActiveJobs, s.state.PluginsCount))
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
