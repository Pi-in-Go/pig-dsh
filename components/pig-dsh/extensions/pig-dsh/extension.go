package pigdsh

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	dshVersion       = "0.1.0"
	statusPrefix     = "dsh-state:"
	statusKey        = "dsh"
	outputCustomType = "dsh-output"
	gitProbeTimeout  = 3 * time.Second
)

// DSHState is the JSON snapshot published via
// ctx.SetStatus("dsh", "dsh-state:"+json) to the pig-dsh D91 frontend.
type DSHState struct {
	Version            string           `json:"version"`
	ProfileName        string           `json:"profileName"`
	Preset             AgentPreset      `json:"preset"`
	Permission         PermissionPreset `json:"permission"`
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

type dshRuntime struct {
	mu sync.RWMutex

	cfg           DSHConfig
	preset        AgentPreset
	permission    PermissionPreset
	planMode      bool
	planFocus     string
	goal          GoalState
	cwd           string
	homeDir       string
	model         string
	gitBranch     string
	gitDirty      bool
	linked        *LinkedSession
	sessions      []SessionSummary
	jobs          *JobManager
	autoAvailable bool

	gitProbeRunning bool
	gitProbePending bool
	shutdown        bool
	probeCancel     context.CancelFunc
	probeWg         sync.WaitGroup
}

func newDSHRuntime() *dshRuntime {
	return &dshRuntime{
		cfg: DSHConfig{
			ProfileName:      "web",
			AgentPreset:      PresetStandard,
			PermissionPreset: PermWorkspaceWrite,
			WebURL:           "http://127.0.0.1:3080",
		},
		preset:        PresetStandard,
		permission:    PermWorkspaceWrite,
		jobs:          NewJobManager(),
		autoAvailable: true,
	}
}

// Extension constructs the pig-dsh PiG v0.9.0 extension.
func Extension() *sdk.Extension {
	ext := sdk.New("pig-dsh")
	rt := newDSHRuntime()

	rt.registerLifecycle(ext)
	rt.registerTools(ext)
	rt.registerCommands(ext)

	return ext
}

func (s *dshRuntime) registerLifecycle(ext *sdk.Extension) {
	ext.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		cwd := ctx.Cwd()
		if cwd == "" {
			cwd, _ = os.Getwd()
		}
		home, _ := os.UserHomeDir()
		projectTrusted := IsProjectExplicitlyTrusted(ctx)
		cfg := LoadDSHConfigWithTrust(cwd, home, "", projectTrusted)
		goal := LoadGoalWithTrust(cwd, projectTrusted)

		ignored := slices.Clone(cfg.IgnoredProjectSettings)
		if !projectTrusted && HasProjectGoal(cwd) {
			ignored = append(ignored, ".dsh-pig/goal.json")
		}
		var trustWarn string
		if len(ignored) > 0 {
			trustWarn = fmt.Sprintf("Project is not trusted; ignored project settings (%s). Run /trust and restart to allow them.", strings.Join(ignored, ", "))
			cfg.Warnings = append(cfg.Warnings, trustWarn)
		}
		model := strings.TrimSpace(ctx.Model())
		if model == "" && cfg.DefaultModel != "" {
			model = cfg.DefaultModel
		}
		if cfg.DefaultModel != "" {
			if ok, err := ctx.SetModelNamed(cfg.DefaultModel); err == nil && ok {
				model = cfg.DefaultModel
			}
		}

		s.mu.Lock()
		s.cfg = cfg
		s.preset = cfg.AgentPreset
		s.permission = cfg.PermissionPreset
		s.goal = goal
		s.cwd = cwd
		s.homeDir = home
		s.model = model
		s.shutdown = false
		s.mu.Unlock()

		if trustWarn != "" && ctx.HasUI() {
			ctx.Notify(trustWarn, "warning")
		}

		s.refreshSessions(ctx)
		s.publishState(ctx)
		s.triggerGitProbe(ctx)
		return nil, nil
	})

	ext.OnEvent(sdk.EventBeforeAgentStart, func(ctx sdk.Context, data map[string]any) (any, error) {
		opts, ok := data["systemPromptOptions"].(map[string]any)
		if !ok || opts == nil {
			return nil, nil
		}
		sections, ok := opts["sections"].(*sdk.SystemPromptSections)
		if !ok || sections == nil {
			return nil, nil
		}
		sections.Set("deepseek-harness", s.buildPromptSection())
		return nil, nil
	})

	ext.OnEvent(sdk.EventTurnStart, func(ctx sdk.Context, data map[string]any) (any, error) {
		s.mu.Lock()
		if hostModel := strings.TrimSpace(ctx.Model()); hostModel != "" {
			s.model = hostModel
		}
		linked := s.linked
		s.mu.Unlock()

		if linked != nil {
			if prompt, _ := data["prompt"].(string); strings.TrimSpace(prompt) != "" {
				_, _ = AppendDSHTurn(linked.DSHPath, "user", prompt)
			}
		}
		s.publishState(ctx)
		return nil, nil
	})

	ext.OnEvent(sdk.EventToolCall, func(ctx sdk.Context, data map[string]any) (any, error) {
		toolName := stringParam(data, "toolName")
		if toolName == "" {
			toolName = stringParam(data, "name")
		}
		input, _ := data["input"].(map[string]any)
		if input == nil {
			input, _ = data["args"].(map[string]any)
		}

		s.mu.RLock()
		perm := s.permission
		planMode := s.planMode
		autoAvailable := s.autoAvailable
		s.mu.RUnlock()

		verdict := EvaluateToolCallWithAuto(perm, planMode, autoAvailable, toolName, input)
		switch verdict.Decision {
		case DecisionDeny:
			return map[string]any{
				"block":  true,
				"reason": verdict.Reason,
			}, nil

		case DecisionPrompt:
			if ctx.HasUI() {
				approved, err := ctx.Confirm("DSH Permission", verdict.Reason+" Allow?")
				okBool, _ := approved.(bool)
				if err != nil || !okBool {
					return map[string]any{
						"block":  true,
						"reason": fmt.Sprintf("Denied %q by user under %s preset.", toolName, PermissionLabel(perm)),
					}, nil
				}
			} else {
				return map[string]any{
					"block":  true,
					"reason": verdict.Reason + " (non-interactive session; switch with /permission danger-full-access)",
				}, nil
			}
		}
		return nil, nil
	})

	ext.OnEvent(sdk.EventTurnEnd, func(ctx sdk.Context, data map[string]any) (any, error) {
		s.mu.RLock()
		linked := s.linked
		s.mu.RUnlock()

		if linked != nil {
			if text := extractAssistantText(data); text != "" {
				_, _ = AppendDSHTurn(linked.DSHPath, "assistant", text)
			}
		}
		s.refreshSessions(ctx)
		s.triggerGitProbe(ctx)
		s.publishState(ctx)
		return nil, nil
	})

	ext.OnEvent(sdk.EventSessionShutdown, func(_ sdk.Context, _ map[string]any) (any, error) {
		s.stopProbes()
		s.jobs.Shutdown()
		return nil, nil
	})
}

func (s *dshRuntime) registerTools(ext *sdk.Extension) {
	ext.RegisterTool(sdk.ToolDefinition{
		Name:        "job_list",
		Label:       "List Background Jobs",
		Description: "List active and recently completed DeepSeek Harness background jobs.",
		Parameters: sdk.Schema{
			"type":       "object",
			"properties": map[string]any{},
		},
		Execute: func(ctx sdk.Context, _ map[string]any) (any, error) {
			jobs := s.jobs.List()
			s.publishState(ctx)
			return map[string]any{
				"jobs":   jobs,
				"active": s.jobs.ActiveCount(),
				"total":  len(jobs),
			}, nil
		},
	})

	ext.RegisterTool(sdk.ToolDefinition{
		Name:        "job_output",
		Label:       "Read Background Job Output",
		Description: "Read buffered stdout/stderr output and status for a DeepSeek Harness background job.",
		Parameters: sdk.Schema{
			"type": "object",
			"properties": map[string]any{
				"id": map[string]any{
					"type":        "string",
					"description": "Background job ID (e.g. job-1)",
				},
				"tail_bytes": map[string]any{
					"type":        "integer",
					"description": "Optional maximum number of trailing bytes to return",
				},
			},
			"required": []string{"id"},
		},
		Execute: func(ctx sdk.Context, args map[string]any) (any, error) {
			id := stringParam(args, "id")
			tail := intParam(args, "tail_bytes", 16384)
			snap, err := s.jobs.Output(id, tail)
			if err != nil {
				return nil, err
			}
			s.publishState(ctx)
			return snap, nil
		},
	})

	ext.RegisterTool(sdk.ToolDefinition{
		Name:        "job_kill",
		Label:       "Kill Background Job",
		Description: "Terminate a running DeepSeek Harness background job and its process group.",
		Parameters: sdk.Schema{
			"type": "object",
			"properties": map[string]any{
				"id": map[string]any{
					"type":        "string",
					"description": "Background job ID to terminate",
				},
			},
			"required": []string{"id"},
		},
		Execute: func(ctx sdk.Context, args map[string]any) (any, error) {
			id := stringParam(args, "id")
			info, err := s.jobs.Kill(id)
			if err != nil {
				return nil, err
			}
			s.publishState(ctx)
			return info, nil
		},
	})
}

func (s *dshRuntime) registerCommands(ext *sdk.Extension) {
	ext.RegisterCommand("permission", sdk.CommandOptions{
		Description: "View or switch DSH permission preset (read-only|workspace-write|danger-full-access|auto|cycle)",
		GetArgumentCompletions: func(prefix string) ([]sdk.AutocompleteItem, error) {
			return filterCompletions(prefix, []sdk.AutocompleteItem{
				{Value: "read-only", Label: "read-only", Description: "Allow read-only tools only"},
				{Value: "workspace-write", Label: "workspace-write", Description: "Allow workspace edits; gate risky shell commands"},
				{Value: "danger-full-access", Label: "danger-full-access", Description: "Unrestricted tool execution"},
				{Value: "auto", Label: "auto", Description: "Per-response review (requires confirmation)"},
				{Value: "cycle", Label: "cycle", Description: "Cycle to next permission preset"},
			}), nil
		},
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdPermission(ctx, args)
		},
	})
	ext.RegisterCommand("plan", sdk.CommandOptions{
		Description: "Enter or exit read-only DSH Plan Mode (/plan [off|<message>])",
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdPlan(ctx, args)
		},
	})
	ext.RegisterCommand("goal", sdk.CommandOptions{
		Description: "Manage persisted DSH GoalBar objective (/goal [<objective>|clear|edit <objective>|pause|resume])",
		GetArgumentCompletions: func(prefix string) ([]sdk.AutocompleteItem, error) {
			return filterCompletions(prefix, []sdk.AutocompleteItem{
				{Value: "clear", Label: "clear", Description: "Clear active GoalBar objective"},
				{Value: "pause", Label: "pause", Description: "Pause active GoalBar objective"},
				{Value: "resume", Label: "resume", Description: "Resume paused GoalBar objective"},
				{Value: "edit ", Label: "edit <objective>", Description: "Update GoalBar objective text"},
			}), nil
		},
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdGoal(ctx, args)
		},
	})
	ext.RegisterCommand("preset", sdk.CommandOptions{
		Description: "View or switch DSH agent preset (ptc|chat|standard|minimal)",
		GetArgumentCompletions: func(prefix string) ([]sdk.AutocompleteItem, error) {
			items := make([]sdk.AutocompleteItem, 0, len(AgentPresetSpecs()))
			for _, spec := range AgentPresetSpecs() {
				items = append(items, sdk.AutocompleteItem{
					Value:       string(spec.ID),
					Label:       string(spec.ID),
					Description: spec.Description,
				})
			}
			return filterCompletions(prefix, items), nil
		},
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdPreset(ctx, args)
		},
	})
	ext.RegisterCommand("feedback", sdk.CommandOptions{
		Description: "Record session feedback to .dsh-pig/feedback.jsonl",
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdFeedback(ctx, args)
		},
	})
	ext.RegisterCommand("compact", sdk.CommandOptions{
		Description: "Compact conversation guidance and summarize active DSH context",
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdCompact(ctx, args)
		},
	})
	ext.RegisterCommand("sessions", sdk.CommandOptions{
		Description: "List discovered DSH v4 and PiG v3 sessions",
		Handler: func(ctx sdk.Context, _ string) error {
			return s.cmdSessions(ctx)
		},
	})
	ext.RegisterCommand("takeover", sdk.CommandOptions{
		Description: "Take over a DSH v4 session with append-only write-back (/takeover <id|unlink>)",
		Handler: func(ctx sdk.Context, args string) error {
			return s.cmdTakeover(ctx, args)
		},
	})
	ext.RegisterCommand("dsh-plugins", sdk.CommandOptions{
		Description: "List active Cordis plugins and services loaded from DSH profile/patch config",
		Handler: func(ctx sdk.Context, _ string) error {
			return s.cmdPlugins(ctx)
		},
	})
	ext.RegisterCommand("dsh-web", sdk.CommandOptions{
		Description: "Show local DSH Web and Piggy/mygo desktop workbench URL & bridge status",
		Handler: func(ctx sdk.Context, _ string) error {
			return s.cmdWeb(ctx)
		},
	})
}

func filterCompletions(prefix string, items []sdk.AutocompleteItem) []sdk.AutocompleteItem {
	p := strings.ToLower(strings.TrimSpace(prefix))
	if p == "" {
		return items
	}
	var out []sdk.AutocompleteItem
	for _, it := range items {
		if strings.HasPrefix(strings.ToLower(it.Value), p) {
			out = append(out, it)
		}
	}
	return out
}

// ── Slash Command Handlers ───────────────────────────────────────────────────

func (s *dshRuntime) cmdPermission(ctx sdk.Context, args string) error {
	arg := strings.TrimSpace(args)
	if arg == "" {
		s.mu.RLock()
		cur := s.permission
		plan := s.planMode
		s.mu.RUnlock()
		msg := fmt.Sprintf("DSH permission preset: %s (options: read-only | workspace-write | danger-full-access | auto)", PermissionLabel(cur))
		if plan {
			msg += " [Plan Mode ACTIVE]"
		}
		return sendCommandOutput(ctx, msg)
	}

	var next PermissionPreset
	if strings.EqualFold(arg, "cycle") {
		s.mu.Lock()
		s.permission = CyclePermissionPreset(s.permission)
		next = s.permission
		s.mu.Unlock()
	} else {
		parsed, ok := NormalizePermissionPreset(arg)
		if !ok {
			return sendCommandOutput(ctx, fmt.Sprintf("Unknown permission preset %q. Valid presets: read-only, workspace-write, danger-full-access, auto.", arg))
		}
		s.mu.Lock()
		s.permission = parsed
		next = parsed
		s.mu.Unlock()
	}
	s.publishState(ctx)
	return sendCommandOutput(ctx, fmt.Sprintf("Permission preset switched to %s.", PermissionLabel(next)))
}

func (s *dshRuntime) cmdPlan(ctx sdk.Context, args string) error {
	arg := strings.TrimSpace(args)
	if strings.EqualFold(arg, "off") || strings.EqualFold(arg, "exit") {
		s.mu.Lock()
		s.planMode = false
		s.planFocus = ""
		s.mu.Unlock()
		s.publishState(ctx)
		return sendCommandOutput(ctx, "Exited Plan Mode. Normal permission preset enforcement restored.")
	}

	s.mu.Lock()
	if arg == "" && s.planMode {
		s.planMode = false
		s.planFocus = ""
		s.mu.Unlock()
		s.publishState(ctx)
		return sendCommandOutput(ctx, "Exited Plan Mode. Normal permission preset enforcement restored.")
	}
	s.planMode = true
	s.planFocus = arg
	s.mu.Unlock()
	s.publishState(ctx)

	if arg != "" {
		return sendCommandOutput(ctx, fmt.Sprintf("Entered Plan Mode (read-only) — focus: %s", arg))
	}
	return sendCommandOutput(ctx, "Entered Plan Mode (read-only). Mutating tools are blocked until /plan off.")
}

func (s *dshRuntime) cmdGoal(ctx sdk.Context, args string) error {
	cwd := s.currentCwd(ctx)
	arg := strings.TrimSpace(args)

	if arg == "" {
		s.mu.RLock()
		g := s.goal
		s.mu.RUnlock()
		if g.Objective == "" {
			return sendCommandOutput(ctx, "No active goal. Set one with /goal <objective>.")
		}
		return sendCommandOutput(ctx, fmt.Sprintf("Current goal [%s]: %s", g.Status, g.Objective))
	}

	fields := strings.Fields(arg)
	sub := strings.ToLower(fields[0])
	switch sub {
	case "clear", "off", "done":
		s.mu.Lock()
		s.goal = GoalState{}
		s.mu.Unlock()
		_ = SaveGoal(cwd, GoalState{})
		s.publishState(ctx)
		return sendCommandOutput(ctx, "Cleared active GoalBar objective.")

	case "pause":
		s.mu.Lock()
		if s.goal.Objective == "" {
			s.mu.Unlock()
			return sendCommandOutput(ctx, "No active goal to pause.")
		}
		s.goal.Status = GoalStatusPaused
		g := s.goal
		s.mu.Unlock()
		_ = SaveGoal(cwd, g)
		s.publishState(ctx)
		return sendCommandOutput(ctx, fmt.Sprintf("Paused goal: %s", g.Objective))

	case "resume":
		s.mu.Lock()
		if s.goal.Objective == "" {
			s.mu.Unlock()
			return sendCommandOutput(ctx, "No goal to resume. Set one with /goal <objective>.")
		}
		s.goal.Status = GoalStatusActive
		g := s.goal
		s.mu.Unlock()
		_ = SaveGoal(cwd, g)
		s.publishState(ctx)
		return sendCommandOutput(ctx, fmt.Sprintf("Resumed goal: %s", g.Objective))

	case "edit":
		objective := strings.TrimSpace(strings.TrimPrefix(arg, fields[0]))
		if objective == "" {
			return sendCommandOutput(ctx, "Usage: /goal edit <objective>")
		}
		g := GoalState{Objective: objective, Status: GoalStatusActive}
		s.mu.Lock()
		s.goal = g
		s.mu.Unlock()
		_ = SaveGoal(cwd, g)
		s.publishState(ctx)
		return sendCommandOutput(ctx, fmt.Sprintf("Updated goal [active]: %s", objective))

	default:
		g := GoalState{Objective: arg, Status: GoalStatusActive}
		s.mu.Lock()
		s.goal = g
		s.mu.Unlock()
		_ = SaveGoal(cwd, g)
		s.publishState(ctx)
		return sendCommandOutput(ctx, fmt.Sprintf("Goal set [active]: %s", arg))
	}
}

func (s *dshRuntime) cmdPreset(ctx sdk.Context, args string) error {
	arg := strings.TrimSpace(args)
	if arg == "" {
		s.mu.RLock()
		cur := s.preset
		s.mu.RUnlock()
		var b strings.Builder
		fmt.Fprintf(&b, "Active DSH agent preset: %s\n", cur)
		for _, p := range ValidAgentPresets() {
			mark := "  "
			if p == cur {
				mark = "* "
			}
			fmt.Fprintf(&b, "%s%s — %s\n", mark, p, PresetDescription(p))
		}
		return sendCommandOutput(ctx, strings.TrimRight(b.String(), "\n"))
	}
	parsed, ok := NormalizeAgentPreset(arg)
	if !ok {
		return sendCommandOutput(ctx, fmt.Sprintf("Unknown agent preset %q. Valid presets: ptc, chat, standard, minimal.", arg))
	}
	s.mu.Lock()
	s.preset = parsed
	s.mu.Unlock()
	s.publishState(ctx)
	return sendCommandOutput(ctx, fmt.Sprintf("Switched DSH agent preset to %s (%s).", parsed, PresetDescription(parsed)))
}

func (s *dshRuntime) cmdFeedback(ctx sdk.Context, args string) error {
	text := strings.TrimSpace(args)
	if text == "" {
		return sendCommandOutput(ctx, "Usage: /feedback <text>")
	}
	cwd := s.currentCwd(ctx)
	s.mu.RLock()
	preset := string(s.preset)
	perm := string(s.permission)
	sessID := ""
	if s.linked != nil {
		sessID = s.linked.DSHID
	}
	s.mu.RUnlock()

	if err := AppendFeedback(cwd, FeedbackEntry{
		Text:      text,
		Preset:    preset,
		PermMode:  perm,
		SessionID: sessID,
	}); err != nil {
		return sendCommandOutput(ctx, fmt.Sprintf("Failed to record feedback: %v", err))
	}
	return sendCommandOutput(ctx, "Feedback recorded to .dsh-pig/feedback.jsonl.")
}

func (s *dshRuntime) cmdCompact(ctx sdk.Context, args string) error {
	st := s.snapshotState()
	var b strings.Builder
	b.WriteString("DSH Context Compaction Guidance:\n")
	fmt.Fprintf(&b, "  Profile: %s | Preset: %s | Permission: %s", st.ProfileName, st.Preset, st.Permission)
	if st.PlanMode {
		b.WriteString(" | Plan Mode: ON")
	}
	b.WriteString("\n")
	if st.Goal.Objective != "" {
		fmt.Fprintf(&b, "  Goal [%s]: %s\n", st.Goal.Status, st.Goal.Objective)
	}
	fmt.Fprintf(&b, "  Active Jobs: %d/%d | Cordis Plugins: %d | Sessions: %d\n",
		st.ActiveJobs, st.TotalJobs, st.PluginsCount, len(st.Sessions))
	if focus := strings.TrimSpace(args); focus != "" {
		fmt.Fprintf(&b, "  Compaction Focus: %s\n", focus)
	}
	b.WriteString("  Tip: Older turns may be summarized while preserving GoalBar state, active jobs, and linked DSH v4 session append-only continuity.")
	return sendCommandOutput(ctx, b.String())
}

func (s *dshRuntime) cmdSessions(ctx sdk.Context) error {
	s.refreshSessions(ctx)
	s.mu.RLock()
	sessions := slices.Clone(s.sessions)
	linked := s.linked
	s.mu.RUnlock()

	if len(sessions) == 0 {
		return sendCommandOutput(ctx, "No DSH v4 or PiG v3 sessions discovered yet.")
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Discovered Sessions (%d):\n", len(sessions))
	for _, sess := range sessions {
		mark := "  "
		if sess.Active {
			mark = "* "
		}
		presetPart := ""
		if sess.AgentPreset != "" {
			presetPart = " [" + sess.AgentPreset + "]"
		}
		fmt.Fprintf(&b, "%s[%s] %s%s — %s (%d msgs)\n", mark, sess.Source, sess.ID, presetPart, sess.Title, sess.MessageCount)
	}
	if linked != nil {
		fmt.Fprintf(&b, "Append-only write-back active: %s -> %s", linked.DSHID, linked.DSHPath)
	}
	return sendCommandOutput(ctx, strings.TrimRight(b.String(), "\n"))
}

func (s *dshRuntime) cmdTakeover(ctx sdk.Context, args string) error {
	arg := strings.TrimSpace(args)
	if strings.EqualFold(arg, "unlink") || strings.EqualFold(arg, "off") {
		s.mu.Lock()
		s.linked = nil
		s.mu.Unlock()
		s.refreshSessions(ctx)
		s.publishState(ctx)
		return sendCommandOutput(ctx, "Unlinked DSH v4 bidirectional append-only write-back.")
	}
	if arg == "" {
		return s.cmdSessions(ctx)
	}

	s.refreshSessions(ctx)
	s.mu.RLock()
	sessions := slices.Clone(s.sessions)
	s.mu.RUnlock()

	target, err := FindSessionByID(sessions, arg)
	if err != nil {
		return sendCommandOutput(ctx, fmt.Sprintf("Takeover failed: %v", err))
	}

	if target.Source == "dsh" || target.Source == "linked" {
		hdr, msgs, lastSeq, err := ReadDSHTranscript(target.DSHPath)
		if err != nil {
			return sendCommandOutput(ctx, fmt.Sprintf("Failed to read DSH session %s: %v", target.ID, err))
		}

		// Translate DSH session into a new PiG session via ctx.NewSession + sdk.SetupFunc.
		setupFn := sdk.SetupFunc(func(mgr sdk.SetupSessionManager) error {
			if target.Title != "" {
				_, _ = mgr.AppendSessionInfo("DSH: " + target.Title)
			}
			_, _ = mgr.AppendCustomEntry(dshLinkCustomType, map[string]any{
				"dshId":       target.ID,
				"dshPath":     target.DSHPath,
				"agentPreset": hdr.AgentPreset,
				"lastSeq":     lastSeq,
			})
			for _, m := range msgs {
				_, _ = mgr.AppendMessage(map[string]any{
					"role":    m.Role,
					"content": m.Content,
				})
			}
			return nil
		})
		_, _ = ctx.NewSession(map[string]any{"setup": setupFn})

		s.mu.Lock()
		s.linked = &LinkedSession{
			DSHID:   target.ID,
			DSHPath: target.DSHPath,
			PigPath: sessionFileFromContext(ctx),
		}
		if hdr.AgentPreset != "" {
			if p, ok := NormalizeAgentPreset(hdr.AgentPreset); ok {
				s.preset = p
			}
		}
		s.mu.Unlock()

		s.refreshSessions(ctx)
		s.publishState(ctx)
		return sendCommandOutput(ctx, fmt.Sprintf(
			"Took over DSH v4 session %s (%d messages translated, lastSeq=%d; append-only write-back active to %s).",
			target.ID, len(msgs), lastSeq, target.DSHPath,
		))
	}

	return sendCommandOutput(ctx, fmt.Sprintf("Selected PiG session %s (%s).", target.ID, target.Path))
}

func (s *dshRuntime) cmdPlugins(ctx sdk.Context) error {
	s.mu.RLock()
	cfg := s.cfg
	s.mu.RUnlock()

	var b strings.Builder
	fmt.Fprintf(&b, "Cordis Plugin & Service Roster (profile: %s, %d entries):\n", cfg.ProfileName, len(cfg.Plugins))
	for _, p := range cfg.Plugins {
		state := "enabled"
		if !p.Enabled {
			state = "disabled"
		}
		pkg := p.Package
		if pkg == "" {
			pkg = "-"
		}
		fmt.Fprintf(&b, "  - %-28s [%s] (%s) %s\n", p.ID, state, p.Source, pkg)
	}
	if len(cfg.Bundles) > 0 {
		fmt.Fprintf(&b, "Profile bundles: %s", strings.Join(cfg.Bundles, ", "))
	}
	return sendCommandOutput(ctx, strings.TrimRight(b.String(), "\n"))
}

func (s *dshRuntime) cmdWeb(ctx sdk.Context) error {
	st := s.snapshotState()
	webURL := st.WebURL
	if webURL == "" {
		webURL = "http://127.0.0.1:3080"
	}
	out := strings.Join([]string{
		"PiG-DSH Web & Piggy/mygo Desktop Bridge:",
		fmt.Sprintf("  Local DSH Web Bridge URL: %s", webURL),
		"  Piggy/mygo Desktop Shell: shell/mygoshell + surfacehost (MemoryLinkPair, zero cgo)",
		"  Start standalone web bridge: pig-dsh-web --host 127.0.0.1 --port 3080",
		"  Integration guide: docs/PIGGY-MYGO-INTEGRATION.md",
	}, "\n")
	return sendCommandOutput(ctx, out)
}

// ── State, Git Probe & Helpers ───────────────────────────────────────────────

func (s *dshRuntime) snapshotState() DSHState {
	s.mu.RLock()
	defer s.mu.RUnlock()

	linkedID := ""
	if s.linked != nil {
		linkedID = s.linked.DSHID
	}
	allJobs := s.jobs.List()
	activeJobs := s.jobs.ActiveCount()
	return DSHState{
		Version:            dshVersion,
		ProfileName:        s.cfg.ProfileName,
		Preset:             s.preset,
		Permission:         s.permission,
		PlanMode:           s.planMode,
		PlanFocus:          s.planFocus,
		Goal:               s.goal,
		Model:              s.model,
		Cwd:                s.cwd,
		GitBranch:          s.gitBranch,
		GitDirty:           s.gitDirty,
		ActiveJobs:         activeJobs,
		TotalJobs:          len(allJobs),
		PluginsCount:       len(s.cfg.Plugins),
		Plugins:            slices.Clone(s.cfg.Plugins),
		LinkedSession:      linkedID,
		Sessions:           slices.Clone(s.sessions),
		WebURL:             s.cfg.WebURL,
		CredentialsPresent: s.cfg.CredentialsPresent,
		Warnings:           slices.Clone(s.cfg.Warnings),
	}
}

func (s *dshRuntime) publishState(ctx sdk.Context) {
	if os.Getenv("PIG_DSH_STOCK_TUI") == "1" {
		return
	}
	if ctx.Mode() != "tui" {
		return
	}
	raw, err := json.Marshal(s.snapshotState())
	if err != nil {
		return
	}
	ctx.SetStatus(statusKey, statusPrefix+string(raw))
}

func (s *dshRuntime) buildPromptSection() string {
	st := s.snapshotState()
	var b strings.Builder
	fmt.Fprintf(&b, "DeepSeek Harness (PiG-DSH) profile=%s preset=%s permission=%s.\n",
		st.ProfileName, st.Preset, st.Permission)
	if st.Preset == PresetChat {
		b.WriteString("Chat preset is ACTIVE: answer conversationally using web search/fetch; avoid workspace mutations unless explicitly asked.\n")
	}
	if st.PlanMode {
		b.WriteString("Plan Mode is ACTIVE (read-only): do not mutate files or run write commands; produce a clear plan.\n")
		if st.PlanFocus != "" {
			fmt.Fprintf(&b, "Plan focus: %s\n", st.PlanFocus)
		}
	}
	if st.Goal.Objective != "" && st.Goal.Status == GoalStatusActive {
		fmt.Fprintf(&b, "Active GoalBar objective: %s\n", st.Goal.Objective)
	}
	return strings.TrimSpace(b.String())
}

func (s *dshRuntime) currentCwd(ctx sdk.Context) string {
	s.mu.RLock()
	cwd := s.cwd
	s.mu.RUnlock()
	if cwd == "" {
		cwd = ctx.Cwd()
	}
	if cwd == "" {
		cwd, _ = os.Getwd()
	}
	return cwd
}

func (s *dshRuntime) refreshSessions(ctx sdk.Context) {
	s.mu.RLock()
	dshHome := s.cfg.DSHHome
	home := s.homeDir
	linked := s.linked
	s.mu.RUnlock()
	if dshHome == "" {
		dshHome = ResolveDSHHome(home)
	}
	pigAgentDir := ResolvePigAgentDir(home)
	activeFile := sessionFileFromContext(ctx)
	discovered := DiscoverSessions(dshHome, pigAgentDir, activeFile, linked)

	s.mu.Lock()
	s.sessions = discovered
	s.mu.Unlock()
}

func (s *dshRuntime) triggerGitProbe(ctx sdk.Context) {
	s.mu.Lock()
	if s.shutdown {
		s.mu.Unlock()
		return
	}
	if s.gitProbeRunning {
		s.gitProbePending = true
		s.mu.Unlock()
		return
	}
	s.gitProbeRunning = true
	cwd := s.cwd
	probeCtx, cancel := context.WithCancel(context.Background())
	s.probeCancel = cancel
	s.probeWg.Add(1)
	s.mu.Unlock()

	go func() {
		defer s.probeWg.Done()
		for {
			branch, dirty := probeGitStatus(probeCtx, cwd)
			s.mu.Lock()
			changed := s.gitBranch != branch || s.gitDirty != dirty
			s.gitBranch = branch
			s.gitDirty = dirty
			again := s.gitProbePending && !s.shutdown
			s.gitProbePending = false
			if !again {
				s.gitProbeRunning = false
				s.probeCancel = nil
			}
			cwd = s.cwd
			s.mu.Unlock()

			if changed && probeCtx.Err() == nil {
				s.publishState(ctx)
			}
			if !again || probeCtx.Err() != nil {
				return
			}
		}
	}()
}

func (s *dshRuntime) stopProbes() {
	s.mu.Lock()
	s.shutdown = true
	cancel := s.probeCancel
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	s.probeWg.Wait()
}

func probeGitStatus(parent context.Context, cwd string) (branch string, dirty bool) {
	if cwd == "" {
		return "", false
	}
	ctx, cancel := context.WithTimeout(parent, gitProbeTimeout)
	defer cancel()

	brCmd := hardenedGitCommand(ctx, cwd, "rev-parse", "--abbrev-ref", "HEAD")
	brOut, err := brCmd.Output()
	if err != nil {
		return "", false
	}
	branch = strings.TrimSpace(string(brOut))

	stCmd := hardenedGitCommand(ctx, cwd, "status", "--porcelain")
	stOut, err := stCmd.Output()
	if err != nil {
		return branch, false
	}
	dirty = len(bytes.TrimSpace(stOut)) > 0
	return branch, dirty
}

// hardenedGitCommand constructs a read-only git command safe to run in an untrusted
// repository: disables fsmonitor, bare-repo auto-discovery, pagers, external diff/textconv,
// optional locks, and interactive prompts.
func hardenedGitCommand(ctx context.Context, cwd string, subArgs ...string) *exec.Cmd {
	args := make([]string, 0, len(subArgs)+10)
	args = append(args,
		"--no-pager",
		"--no-optional-locks",
		"-c", "core.fsmonitor=false",
		"-c", "safe.bareRepository=explicit",
		"-c", "diff.external=",
		"-c", "diff.textconv=",
		"-c", "core.pager=cat",
	)
	args = append(args, subArgs...)
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = cwd
	cmd.Env = append(os.Environ(),
		"GIT_OPTIONAL_LOCKS=0",
		"GIT_PAGER=cat",
		"GIT_EXTERNAL_DIFF=",
		"GIT_TERMINAL_PROMPT=0",
	)
	return cmd
}

func sendCommandOutput(ctx sdk.Context, text string) error {
	if ctx.HasUI() && !strings.Contains(text, "\n") {
		ctx.Notify(text, "info")
		return nil
	}
	_ = ctx.SendMessage(outputCustomType, text, true, sdk.SendMessageOptions{TriggerTurn: sdk.Bool(false)})
	return nil
}

func sessionFileFromContext(ctx sdk.Context) string {
	if sf, err := ctx.GetSessionFile(); err == nil && sf != nil {
		return strings.TrimSpace(*sf)
	}
	return ""
}

func extractAssistantText(data map[string]any) string {
	if data == nil {
		return ""
	}
	if msg, ok := data["message"].(map[string]any); ok {
		if txt := extractAnyText(msg["content"]); txt != "" {
			return txt
		}
	}
	if txt := extractAnyText(data["text"]); txt != "" {
		return txt
	}
	return extractAnyText(data["content"])
}

func stringParam(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func intParam(m map[string]any, key string, fallback int) int {
	if m == nil {
		return fallback
	}
	switch v := m[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return fallback
	}
}
