package frontend

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
	"github.com/MichaelKinsy/pigpen/piglets/pig-tern/frontend/terntest"
	"github.com/stencil-hq/tern-sdk/go/tern"
)

func TestTernNativeBrandWelcomeAndStructuredTranscript(t *testing.T) {
	host := terntest.NewHost(t)
	host.OpenReady(Frontend(), nil)

	// Seed DSHState via footer first so welcome, side region, and turn footer have real state.
	statePayload, _ := json.Marshal(DSHState{
		Version:      "0.1.0",
		ProfileName:  "web",
		Preset:       "ptc",
		Permission:   "workspace-write",
		PlanMode:     true,
		PlanFocus:    "Refactor job manager",
		Goal:         GoalState{Objective: "Ship native Tern surface", Status: "active"},
		Model:        "deepseek-chat",
		Cwd:          "/workspace/demo",
		GitBranch:    "main",
		GitDirty:     true,
		ActiveJobs:   1,
		TotalJobs:    3,
		PluginsCount: 4,
		Sessions: []SessionSummary{
			{ID: "s-1", Source: "dsh", Title: "Main thread", Active: true},
		},
		Warnings: []string{"profile patch warning"},
	})
	footerOps := host.ApplyOps(fe.Op{
		Kind:   fe.Insert,
		Region: fe.RegionDock,
		ID:     "footer",
		Index:  0,
		Node: fe.Footer{
			Model:             "deepseek-chat",
			Cwd:               "/workspace/demo",
			GitBranch:         "main",
			ContextUsage:      fe.ContextUsage{Percent: 25, ContextWindow: 128000},
			ExtensionStatuses: []string{dshStatePrefix + string(statePayload), "custom-status"},
		},
	})

	// Raw dsh-state JSON marker must never appear in any wire node.
	if strings.Contains(mustMarshalOps(t, footerOps), dshStatePrefix) {
		t.Fatalf("raw %q machine marker leaked into wire ops", dshStatePrefix)
	}

	// Startup header becomes pig-dsh's branded welcome card (never upstream vendor name).
	ops := host.ApplyOps(fe.Op{
		Kind:   fe.Insert,
		Region: fe.RegionMain,
		ID:     "header",
		Index:  0,
		Node: fe.Lines{
			Lines: []string{"  pig v0.9.0", "  ctrl+o expand · esc interrupt"},
			Click: &fe.Area{Row: 0, Column: 0, Rows: 2, Columns: 6},
		},
	})
	welcomes := terntest.NodesByRole(ops, "dsh.welcome")
	if len(welcomes) != 1 {
		t.Fatalf("expected 1 dsh.welcome node, got %d in %#v", len(welcomes), ops)
	}
	if welcomes[0]["k"] != tern.KindCard {
		t.Fatalf("welcome kind = %v, want %q", welcomes[0]["k"], tern.KindCard)
	}
	head := terntest.StringProp(welcomes[0], "head")
	if !strings.Contains(head, ">_ pig-dsh") {
		t.Fatalf("welcome head = %q, want >_ pig-dsh brand", head)
	}
	if strings.Contains(strings.ToLower(head), "deepseek") {
		t.Fatalf("welcome head %q must not contain upstream vendor name", head)
	}

	// Structured transcript options advertised through Or().
	st, ok := host.Session().(fe.StructuredTranscriptSession)
	if !ok {
		t.Fatalf("session %T does not implement StructuredTranscriptSession", host.Session())
	}
	stOpts := st.StructuredTranscript()
	if !stOpts.Toasts || !stOpts.AssistantTurns || !stOpts.FormCards {
		t.Fatalf("StructuredTranscript = %+v, want all true", stOpts)
	}

	// Verify SideRegion (status, context meter, GoalBar, sessions, warnings) and DockHeader (GoalBar + Plan).
	if side := terntest.NodesByRole(footerOps, "dsh.sidebar"); len(side) == 0 {
		t.Fatalf("expected dsh.sidebar node in footer ops")
	}
	if goalCard := terntest.NodesByRole(footerOps, "dsh.sidebar.goal"); len(goalCard) == 0 {
		t.Fatalf("expected dsh.sidebar.goal node in footer ops")
	}
	if dockGoal := terntest.NodesByRole(footerOps, "dsh.dock.goal"); len(dockGoal) == 0 {
		t.Fatalf("expected dsh.dock.goal banner in dock header")
	}
	if dockPlan := terntest.NodesByRole(footerOps, "dsh.dock.plan"); len(dockPlan) == 0 {
		t.Fatalf("expected dsh.dock.plan banner in dock header")
	}

	// Toast, compaction divider (ToastMapper), AssistantTurn (+ AssistantTurnFooter), and approval FormCard.
	ops = host.ApplyOps(
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "toast1",
			Index:  1,
			Node:   fe.Toast{Level: fe.ToastWarning, Text: "read-only mode active", Source: "policy"},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "toast2",
			Index:  2,
			Node:   fe.Toast{Level: fe.ToastInfo, Text: "Context compacted"},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "turn1",
			Index:  3,
			Node: fe.AssistantTurn{
				Parts: []fe.AssistantPart{
					{ID: "m0", Markdown: &fe.MarkdownText{Role: fe.RoleAssistant, Text: "Updated `jobs.go`."}},
				},
				TurnUsage: &fe.TurnUsage{Duration: 1800 * time.Millisecond},
			},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "form1",
			Index:  4,
			Node: fe.FormCard{
				FormID: "approve-1",
				Title:  "DSH Permission",
				Sections: []fe.FormSection{{
					ID:          "s1",
					Description: "Allow bash command: git status?",
					Fields: []fe.FormField{{
						ID:       "decision",
						Kind:     "select",
						Label:    "Decision",
						Required: true,
						Options: []fe.FormOption{
							{Value: "allow", Label: "Allow once"},
							{Value: "deny", Label: "Reject"},
						},
					}},
				}},
			},
		},
	)

	if toasts := terntest.NodesByKind(ops, tern.KindToast); len(toasts) == 0 {
		t.Fatalf("expected native toast node")
	}
	if rules := terntest.NodesByRole(ops, "dsh.compaction"); len(rules) != 1 || rules[0]["k"] != tern.KindRule {
		t.Fatalf("expected 1 KindRule dsh.compaction node, got %#v", rules)
	}
	if footers := terntest.NodesByRole(ops, "dsh.turn.footer"); len(footers) != 1 {
		t.Fatalf("expected 1 dsh.turn.footer node, got %d", len(footers))
	}
	approvals := terntest.NodesByRole(ops, "dsh.approval")
	if len(approvals) != 1 || approvals[0]["k"] != tern.KindCard {
		t.Fatalf("expected 1 KindCard dsh.approval node, got %#v", approvals)
	}

	// Clicking option 1 submits FormSubmit to PiG.
	choices := terntest.NodesByRole(ops, "dsh.approval.choice")
	if len(choices) != 2 {
		t.Fatalf("expected 2 dsh.approval.choice buttons, got %d", len(choices))
	}
	choiceID, _ := choices[0]["id"].(string)
	host.Event(`{"ev":"action","sf":"pig","id":` + mustQuote(choiceID) + `,"act":"dsh.pick.0"}`)
	host.Sync()
	submits := host.FormSubmits()
	if len(submits) != 1 || !submits[0].Submitted || submits[0].Values["decision"] != "allow" {
		t.Fatalf("FormSubmits = %+v, want submitted decision=allow", submits)
	}
	if ignored := host.IgnoredActions(); len(ignored) != 0 {
		t.Fatalf("IgnoredActions = %+v, want empty", ignored)
	}
}

func TestTernNativeToolMappingAndActivityGrouping(t *testing.T) {
	host := terntest.NewHost(t)
	host.OpenReady(Frontend(), nil)

	jobJSON := `{"jobs":[{"id":"job-1","command":"go test ./...","status":"running","exitCode":0}],"active":1,"total":1}`
	ops := host.ApplyOps(
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.bash",
			Index:  0,
			Node: fe.ToolCard{
				Name:      "bash",
				Status:    fe.ToolDone,
				Arguments: map[string]any{"command": "go test ./...", "workdir": "/workspace"},
				Output:    "ok",
				Elapsed:   250 * time.Millisecond,
			},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.edit",
			Index:  1,
			Node: fe.ToolCard{
				Name:      "edit",
				Status:    fe.ToolDone,
				Arguments: map[string]any{"file_path": "main.go"},
				Diff:      &fe.Diff{Path: "main.go", Text: "--- a/main.go\n+++ b/main.go\n@@ -1 +1 @@\n-old\n+new\n"},
			},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.jobs",
			Index:  2,
			Node: fe.ToolCard{
				Name:   "job_list",
				Status: fe.ToolDone,
				Output: jobJSON,
			},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.todo",
			Index:  3,
			Node: fe.ToolCard{
				Name:   "todo_write",
				Status: fe.ToolDone,
				Arguments: map[string]any{
					"todos": []any{
						map[string]any{"content": "Wire Tern frontend", "status": "completed"},
						map[string]any{"content": "Run tests", "status": "in_progress"},
					},
				},
			},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.sub",
			Index:  4,
			Node: fe.ToolCard{
				Name:      "subagent",
				Status:    fe.ToolDone,
				Arguments: map[string]any{"name": "reviewer", "description": "Audit diff"},
				Output:    "Looks good.",
			},
		},
	)

	if shells := terntest.NodesByRole(ops, "dsh.tool.shell"); len(shells) != 1 || shells[0]["k"] != tern.KindShell {
		t.Fatalf("expected 1 KindShell dsh.tool.shell, got %#v", shells)
	}
	if diffs := terntest.NodesByRole(ops, "dsh.tool.diff"); len(diffs) != 1 || diffs[0]["k"] != tern.KindDiff {
		t.Fatalf("expected 1 KindDiff dsh.tool.diff, got %#v", diffs)
	}
	if tables := terntest.NodesByRole(ops, "dsh.jobs.table"); len(tables) != 1 || tables[0]["k"] != tern.KindTable {
		t.Fatalf("expected 1 KindTable dsh.jobs.table, got %#v", tables)
	}
	if checks := terntest.NodesByRole(ops, "dsh.tool.todo"); len(checks) != 1 || checks[0]["k"] != tern.KindChecklist {
		t.Fatalf("expected 1 KindChecklist dsh.tool.todo, got %#v", checks)
	}
	if agents := terntest.NodesByRole(ops, "dsh.tool.subagent"); len(agents) != 1 || agents[0]["k"] != tern.KindAgent {
		t.Fatalf("expected 1 KindAgent dsh.tool.subagent, got %#v", agents)
	}

	// Consecutive read calls fold into a single "Read file ×2" group node.
	groupOps := host.ApplyOps(
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.r1",
			Index:  5,
			Node:   fe.ToolCard{Name: "read", Status: fe.ToolDone, Arguments: map[string]any{"file_path": "a.go"}},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionMain,
			ID:     "t.r2",
			Index:  6,
			Node:   fe.ToolCard{Name: "read", Status: fe.ToolDone, Arguments: map[string]any{"file_path": "b.go"}},
		},
	)
	groups := terntest.NodesByRole(groupOps, "dsh.group.read")
	if len(groups) != 1 {
		t.Fatalf("expected 1 dsh.group.read node, got %d in %#v", len(groups), groupOps)
	}
	if title := terntest.StringProp(groups[0], "title"); title != "Read file ×2" {
		t.Fatalf("group title = %q, want %q", title, "Read file ×2")
	}
	if ignored := host.IgnoredActions(); len(ignored) != 0 {
		t.Fatalf("IgnoredActions = %+v, want empty", ignored)
	}
}

func TestTernNativeWorkingStopReceiptAndShiftTabKey(t *testing.T) {
	host := terntest.NewHost(t)
	host.OpenReady(Frontend(), nil)

	// Mount editor and footer.
	_ = host.ApplyOps(
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionDock,
			ID:     "editor",
			Index:  0,
			Node:   fe.Editor{Text: "", Sendable: true},
		},
		fe.Op{
			Kind:   fe.Insert,
			Region: fe.RegionDock,
			ID:     "footer",
			Index:  1,
			Node:   fe.Footer{Model: "deepseek-chat"},
		},
	)

	// Shift+Tab sends "/permission cycle" through Env.Send (matching ANSI frontend).
	if !host.Session().HandleInput("\x1b[Z") {
		t.Fatalf("Shift+Tab was not consumed by OnKey")
	}
	if sends := host.Sends(); len(sends) != 1 || sends[0] != "/permission cycle" {
		t.Fatalf("Sends = %+v, want [/permission cycle]", sends)
	}

	// Working row renders with Stop button wired to Env.Interrupt.
	workOps := host.ApplyOps(fe.Op{
		Kind:   fe.Insert,
		Region: fe.RegionDock,
		ID:     "working",
		Index:  0,
		Node: fe.Working{
			Message:       "Thinking",
			Interruptible: true,
			StartedAt:     time.Now().Add(-2 * time.Second),
		},
	})
	stops := terntest.NodesByRole(workOps, "dsh.working.stop")
	if len(stops) != 1 || stops[0]["k"] != tern.KindButton {
		t.Fatalf("expected 1 KindButton dsh.working.stop, got %#v", stops)
	}
	stopID, _ := stops[0]["id"].(string)
	host.Event(`{"ev":"action","sf":"pig","id":` + mustQuote(stopID) + `,"act":"click"}`)
	host.Sync()
	if host.Interrupts() != 1 {
		t.Fatalf("Interrupts = %d, want 1", host.Interrupts())
	}

	// Removing working emits the post-turn receipt once idle.
	idleOps := host.ApplyOps(fe.Op{
		Kind:   fe.Remove,
		Region: fe.RegionDock,
		ID:     "working",
	})
	if receipts := terntest.NodesByRole(idleOps, "dsh.receipt"); len(receipts) != 1 {
		t.Fatalf("expected 1 dsh.receipt node when idle, got %d", len(receipts))
	}

	// Dock fe.Lines carrying dsh-state: must be hidden by DockLinesMapper.
	carrierOps := host.ApplyOps(fe.Op{
		Kind:   fe.Insert,
		Region: fe.RegionDock,
		ID:     "dock.carrier",
		Index:  2,
		Node:   fe.Lines{Lines: []string{"dsh-state:{\"preset\":\"ptc\"}"}},
	})
	if strings.Contains(mustMarshalOps(t, carrierOps), dshStatePrefix) {
		t.Fatalf("dsh-state dock carrier leaked into wire ops")
	}
	if ignored := host.IgnoredActions(); len(ignored) != 0 {
		t.Fatalf("IgnoredActions = %+v, want empty", ignored)
	}
}

func TestTernNativeOptOutsNonTernAndMidRunFallback(t *testing.T) {
	// 1. Non-Tern environment opens ANSI fallback directly.
	var ansiBuf bytes.Buffer
	sess, err := Frontend().Open(fe.Env{
		Out:     &ansiBuf,
		Columns: 100,
		Getenv:  func(string) string { return "" },
	})
	if err != nil || sess == nil {
		t.Fatalf("non-Tern Open = (%v, %v), want ANSI session", sess, err)
	}
	if _, ok := sess.(*dshSession); !ok {
		t.Fatalf("non-Tern session type = %T, want *dshSession", sess)
	}
	_ = sess.Close()

	// 2. PIG_TUI_NATIVE=0 opts out of Tern native and runs ANSI even in Tern.
	ansiBuf.Reset()
	sess, err = Frontend().Open(fe.Env{
		Out:     &ansiBuf,
		Columns: 100,
		Getenv: func(k string) string {
			switch k {
			case "TERM_PROGRAM":
				return "tern"
			case "PIG_TUI_NATIVE":
				return "0"
			default:
				return ""
			}
		},
	})
	if err != nil || sess == nil {
		t.Fatalf("PIG_TUI_NATIVE=0 Open = (%v, %v), want ANSI session", sess, err)
	}
	if _, ok := sess.(*dshSession); !ok {
		t.Fatalf("PIG_TUI_NATIVE=0 session type = %T, want *dshSession", sess)
	}
	_ = sess.Close()

	// 3. PIG_DSH_STOCK_TUI=1 declines both native and ANSI (PiG stock TUI).
	sess, err = Frontend().Open(fe.Env{
		Out:     &ansiBuf,
		Columns: 100,
		Getenv: func(k string) string {
			switch k {
			case "TERM_PROGRAM":
				return "tern"
			case "PIG_DSH_STOCK_TUI":
				return "1"
			default:
				return ""
			}
		},
	})
	if err != nil || sess != nil {
		t.Fatalf("PIG_DSH_STOCK_TUI=1 Open = (%v, %v), want (nil, nil)", sess, err)
	}

	// 4. Mid-run fallback hands over from Tern native to ANSI cleanly.
	host := terntest.NewHost(t)
	host.OpenReady(Frontend(), map[string]string{"PIG_CODING_AGENT_DIR": t.TempDir()})
	_ = host.ApplyOps(
		fe.Op{Kind: fe.Insert, Region: fe.RegionMain, ID: "u1", Index: 0, Node: fe.MarkdownText{Role: fe.RoleUser, Text: "hello dsh fallback"}},
		fe.Op{Kind: fe.Insert, Region: fe.RegionDock, ID: "editor", Index: 0, Node: fe.Editor{Text: "hello", Sendable: true}},
	)
	host.Out().Take()
	// Simulate Tern closing the surface mid-run ("gone" on surface "pig").
	host.Event(`{"ev":"gone","ids":["pig"]}`)
	host.Eventually("mid-run ANSI fallback output", func() bool {
		_ = host.Session().Apply(fe.Frame{
			Ops: []fe.Op{{
				Kind:   fe.Update,
				Region: fe.RegionDock,
				ID:     "editor",
				Node:   fe.Editor{Text: "draft after fallback", Sendable: true},
			}},
		})
		plain := tui.StripTerminalSequences(host.Out().Peek())
		return strings.Contains(plain, "PiG-DSH") && strings.Contains(plain, "hello dsh fallback") && strings.Contains(plain, "draft after fallback")
	})
	if len(host.Fallbacks()) != 0 {
		t.Fatalf("Or() should absorb mid-run fallback into ANSI rather than calling host Env.Fallback: %+v", host.Fallbacks())
	}
}
func mustMarshalOps(t *testing.T, ops []any) string {
	t.Helper()
	b, err := json.Marshal(ops)
	if err != nil {
		t.Fatalf("marshal ops: %v", err)
	}
	return string(b)
}

func mustQuote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}
