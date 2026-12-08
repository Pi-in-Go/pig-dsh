package frontend

import (
	"encoding/json"
	"fmt"
	"math"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
	ternfe "github.com/MichaelKinsy/pigpen/piglets/pig-tern/frontend"
	"github.com/stencil-hq/tern-sdk/go/tern"
	"github.com/stencil-hq/tern-sdk/go/tern/ui"
)

const (
	dshBrandName    = "pig-dsh"
	dshBrandVersion = "0.1.0"
)

// dshNativeUIState holds interactive native-Tern state shared across hooks
// (sidebar refresh trigger and the latest decoded DSHState snapshot).
type dshNativeUIState struct {
	mu      sync.Mutex
	refresh func()
	state   *DSHState
}

func (u *dshNativeUIState) setRefresh(fn func()) {
	u.mu.Lock()
	u.refresh = fn
	u.mu.Unlock()
}

func (u *dshNativeUIState) updateState(st DSHState) {
	u.mu.Lock()
	cp := st
	u.state = &cp
	u.mu.Unlock()
}

func (u *dshNativeUIState) cachedState() (DSHState, bool) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.state == nil {
		return DSHState{}, false
	}
	return *u.state, true
}

// handleKey maps pig-dsh's ANSI permission cycling shortcut (Shift+Tab ->
// "/permission cycle") when running natively in Tern.
func (u *dshNativeUIState) handleKey(ev ternfe.KeyEvent) bool {
	if ev.Key.Is("shift+tab") || ev.Raw == "\x1b[Z" {
		if ev.Send != nil {
			ev.Send("/permission cycle")
		}
		return true
	}
	return false
}

// dshNativeFrontend wraps ternfe.FrontendWith so that:
//   - PIG_DSH_STOCK_TUI=1 declines both native and ANSI (falling back to PiG's stock TUI).
//   - A nil Getenv on fe.Env (used by some unit tests) declines cleanly.
type dshNativeFrontend struct {
	inner fe.Frontend
}

func newDSHNativeFrontend() fe.Frontend {
	uiState := &dshNativeUIState{}
	return dshNativeFrontend{
		inner: ternfe.FrontendWith(ternfe.Options{
			Brand: &ternfe.Brand{
				Name:    dshBrandName,
				Version: dshBrandVersion,
				Welcome: func(ctx ternfe.WelcomeContext) (tern.WireNode, bool) {
					return dshWelcomeNode(ctx, uiState)
				},
			},
			ToolMapper:  dshToolMapper,
			ToolGrouper: dshToolGrouper(),
			SideRegion: &ternfe.SideRegion{
				Side:       ui.SideRight,
				Variant:    ui.OverlayEdge,
				Size:       ui.SizeSM,
				Role:       "dsh.sidebar",
				Head:       ui.T(">_ " + dshBrandName),
				SetRefresh: uiState.setRefresh,
				Nodes: func(ctx ternfe.SideRegionContext) []tern.Element {
					return dshSideRegionNodes(ctx, uiState)
				},
			},
			WorkingRenderer: dshWorkingRenderer,
			TurnReceipt: func(ctx ternfe.TurnReceiptContext) (tern.Element, bool) {
				return dshTurnReceipt(ctx, uiState)
			},
			DockHeader: &ternfe.DockHeader{
				Role: "dsh.dock.header",
				Nodes: func(ctx ternfe.DockHeaderContext) []tern.Element {
					return dshDockHeaderNodes(ctx, uiState)
				},
			},
			OverlayMapper: dshOverlayMapper,
			FormCardRenderer: &ternfe.FormCardRenderer{
				Build:    dshFormCardBuild,
				OnAction: dshFormCardAction,
			},
			ToastMapper: dshToastMapper,
			AssistantTurnFooter: func(ctx ternfe.AssistantTurnContext) (tern.WireNode, bool) {
				return dshAssistantTurnFooter(ctx, uiState)
			},
			FooterFilter: func(f fe.Footer) fe.Footer {
				return dshFooterFilter(f, uiState)
			},
			DockLinesMapper: dshDockLinesMapper,
			OnKey:           uiState.handleKey,
			StructuredTranscript: fe.StructuredTranscriptOptions{
				Toasts:         true,
				AssistantTurns: true,
				FormCards:      true,
			},
		}),
	}
}

func (f dshNativeFrontend) Open(env fe.Env) (fe.Session, error) {
	if env.Getenv == nil {
		return nil, nil
	}
	if env.Getenv("PIG_DSH_STOCK_TUI") == "1" {
		return nil, nil
	}
	return f.inner.Open(env)
}

// dshWelcomeNode builds pig-dsh's native Tern welcome card replacing PiG's
// startup header lines. Uses pig-dsh's own name and ">_" mark, never upstream's,
// and surfaces real DSHState fields when the extension snapshot has arrived.
func dshWelcomeNode(ctx ternfe.WelcomeContext, uiState *dshNativeUIState) (tern.WireNode, bool) {
	name := strings.TrimSpace(ctx.Name)
	if name == "" {
		name = dshBrandName
	}
	ver := strings.TrimSpace(ctx.Version)
	var st DSHState
	hasState := false
	if uiState != nil {
		st, hasState = uiState.cachedState()
	}
	if hasState && strings.TrimSpace(st.Version) != "" {
		ver = strings.TrimSpace(st.Version)
	}
	head := ">_ " + name
	if ver != "" {
		head += " (v" + strings.TrimPrefix(ver, "v") + ")"
	}

	children := []tern.WireNode{}
	if hasState {
		var spans []any
		addSep := func() {
			if len(spans) > 0 {
				spans = append(spans, map[string]any{"t": " · ", "s": "dim"})
			}
		}
		if p := strings.TrimSpace(st.ProfileName); p != "" {
			spans = append(spans, map[string]any{"t": "profile:", "s": "dim"}, map[string]any{"t": p, "s": "mono"})
		}
		if pr := strings.TrimSpace(st.Preset); pr != "" {
			addSep()
			spans = append(spans, map[string]any{"t": "preset:", "s": "dim"}, map[string]any{"t": pr, "s": "accent"})
		}
		if perm := strings.TrimSpace(st.Permission); perm != "" {
			addSep()
			permLabel := dshPermissionBadgeText(st.Permission, st.PlanMode)
			spans = append(spans, map[string]any{"t": permLabel, "s": dshPermissionSpanStyle(st.Permission, st.PlanMode)})
		}
		if st.PluginsCount > 0 {
			addSep()
			spans = append(spans, map[string]any{"t": fmt.Sprintf("plugins:%d", st.PluginsCount), "s": "muted"})
		}
		if len(spans) > 0 {
			children = append(children, tern.WireNode{
				ID: ctx.ID + ".meta",
				K:  tern.KindText,
				P:  map[string]any{"spans": spans},
			})
		}
	}

	children = append(children, tern.WireNode{
		ID: ctx.ID + ".sub",
		K:  tern.KindText,
		P: map[string]any{
			"spans": []any{
				map[string]any{"t": "PiG", "s": "accent"},
				map[string]any{"t": " · ", "s": "dim"},
				map[string]any{"t": "/permission", "s": "mono"},
				map[string]any{"t": " policy · ", "s": "dim"},
				map[string]any{"t": "/preset", "s": "mono"},
				map[string]any{"t": " preset · ", "s": "dim"},
				map[string]any{"t": "/plan", "s": "mono"},
				map[string]any{"t": " plan · ", "s": "dim"},
				map[string]any{"t": "/goal", "s": "mono"},
				map[string]any{"t": " goal · ", "s": "dim"},
				map[string]any{"t": "shift+tab", "s": "mono"},
				map[string]any{"t": " cycle permissions", "s": "dim"},
			},
		},
	})

	return tern.WireNode{
		ID: ctx.ID,
		K:  tern.KindCard,
		P: map[string]any{
			"role": "dsh.welcome",
			"head": head,
		},
		C: children,
	}, true
}

// dshToolMapper maps DSH and stock PiG tools to native TSP kinds using upstream
// DSH tool titles (packages/client/ui-conversation/src/client/locales.ts and
// packages/client/ui-tool/src/client/tool/models/tool-call-model.ts).
func dshToolMapper(id string, tool fe.ToolCard) (ternfe.ToolPresentation, bool) {
	name := strings.ToLower(strings.TrimSpace(tool.Name))
	argStr := func(keys ...string) string {
		if tool.Arguments == nil {
			return ""
		}
		for _, k := range keys {
			if v, ok := tool.Arguments[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}

	switch name {
	case "bash", "pwsh", "shell", "exec_command", "run_command":
		cmd := oneLineDSH(argStr("command", "cmd"))
		if cmd == "" {
			cmd = oneLineDSH(strings.TrimPrefix(strings.TrimSpace(tool.Header), "$ "))
		}
		title := "Bash"
		lang := "bash"
		if name == "pwsh" {
			title = "Pwsh"
			lang = "powershell"
		}
		workdir := argStr("workdir", "cwd")
		running := tool.Status == fe.ToolRunning || tool.Status == fe.ToolPending
		props := map[string]any{
			"lang": lang,
			"presentation": map[string]any{
				"kind":    "command",
				"command": cmd,
				"running": running,
				"output":  tool.Output,
			},
			"preview":    map[string]any{"lines": 6},
			"liveOrigin": running,
		}
		if workdir != "" && workdir != "." {
			props["cwd"] = workdir
		}
		var meta []any
		if desc := oneLineDSH(argStr("description")); desc != "" {
			meta = append(meta, desc)
		}
		if workdir != "" && workdir != "." {
			meta = append(meta, workdir)
		}
		if tool.Elapsed > 0 {
			meta = append(meta, formatDSHDuration(tool.Elapsed))
		}
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P: map[string]any{
					"text": tool.Output,
					"lang": "text",
				},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindShell,
			Role:       "dsh.tool.shell",
			Title:      title,
			Target:     cmd,
			TargetKind: "command",
			Badges:     dshToolStatusBadges(tool.Status),
			Meta:       meta,
			Props:      props,
			Body:       body,
		}, true

	case "edit", "write", "apply_patch", "str_replace_editor":
		return mapDSHDiffTool(id, name, tool, argStr), true

	case "read", "read_file", "read_image":
		p := argStr("file_path", "path", "file")
		title := "Read"
		if name == "read_image" {
			title = "Read image"
		}
		var meta []any
		if off, ok := dshArgInt(tool.Arguments, "offset"); ok && off > 0 {
			if lim, ok2 := dshArgInt(tool.Arguments, "limit"); ok2 && lim > 0 {
				meta = append(meta, fmt.Sprintf("L%d-%d", off, off+lim-1))
			} else {
				meta = append(meta, fmt.Sprintf("L%d+", off))
			}
		}
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P: map[string]any{
					"text": tool.Output,
					"lang": dshLangFromPath(p),
				},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.read",
			Title:      title,
			Target:     p,
			TargetKind: "path",
			Meta:       meta,
			Body:       body,
		}, true

	case "grep", "glob", "find", "ls", "search":
		title := "Search"
		targetKind := "pattern"
		target := argStr("pattern", "query", "path")
		switch name {
		case "grep":
			title = "Grep"
		case "glob":
			title = "Glob"
		case "find":
			title = "Search"
		case "ls":
			title = "Read"
			target = argStr("path")
			if target == "" {
				target = "."
			}
			targetKind = "path"
		}
		var meta []any
		if p := argStr("path"); p != "" && p != target {
			meta = append(meta, p)
		}
		if inc := argStr("include", "glob"); inc != "" {
			meta = append(meta, inc)
		}
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P: map[string]any{
					"text": tool.Output,
					"lang": "text",
				},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.search",
			Title:      title,
			Target:     target,
			TargetKind: targetKind,
			Meta:       meta,
			Body:       body,
		}, true

	case "job_list":
		return mapDSHJobListTool(id, tool), true

	case "job_output":
		jobID := argStr("id")
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P: map[string]any{
					"text": tool.Output,
					"lang": "text",
				},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.job_output",
			Title:      "Read job output",
			Target:     jobID,
			TargetKind: "text",
			Body:       body,
		}, true

	case "job_kill":
		jobID := argStr("id")
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindText,
				P:  map[string]any{"text": oneLineDSH(tool.Output)},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.job_kill",
			Title:      "Cancel background job",
			Target:     jobID,
			TargetKind: "text",
			Body:       body,
		}, true

	case "todo_write":
		return mapDSHTodoTool(id, tool), true

	case "subagent", "subagent_fork", "spawn_teammate":
		return mapDSHSubagentTool(id, name, tool, argStr), true

	case "run_code", "cua_run_code":
		desc := oneLineDSH(argStr("description"))
		code := argStr("code", "source")
		var body []tern.WireNode
		if code != "" {
			body = append(body, tern.WireNode{
				ID: id + ".code",
				K:  tern.KindCode,
				P: map[string]any{
					"text": code,
					"lang": "typescript",
				},
			})
		}
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P: map[string]any{
					"text": tool.Output,
					"lang": "text",
				},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.code",
			Title:      "Source code",
			Target:     desc,
			TargetKind: "text",
			Body:       body,
		}, true

	case "web_search", "web_fetch":
		title := "Search"
		target := argStr("query", "q")
		targetKind := "query"
		if name == "web_fetch" {
			title = "Fetch"
			target = argStr("url", "uri")
			targetKind = "text"
		}
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindCode,
				P:  map[string]any{"text": tool.Output, "lang": "text"},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.web",
			Title:      title,
			Target:     target,
			TargetKind: targetKind,
			Body:       body,
		}, true

	case "ask_user_question":
		q := oneLineDSH(argStr("question", "prompt", "title"))
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindText,
				P:  map[string]any{"text": tool.Output},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.ask",
			Title:      "Ask question",
			Target:     q,
			TargetKind: "text",
			Body:       body,
		}, true

	case "create_goal", "get_goal", "update_goal":
		title := "Update goal"
		switch name {
		case "create_goal":
			title = "Create goal"
		case "get_goal":
			title = "View goal"
		}
		target := oneLineDSH(argStr("objective", "goal", "description"))
		var body []tern.WireNode
		if strings.TrimSpace(tool.Output) != "" {
			body = append(body, tern.WireNode{
				ID: id + ".out",
				K:  tern.KindText,
				P:  map[string]any{"text": tool.Output},
			})
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.goal",
			Title:      title,
			Target:     target,
			TargetKind: "text",
			Body:       body,
		}, true
	}

	return ternfe.ToolPresentation{}, false
}

func mapDSHDiffTool(id, name string, tool fe.ToolCard, argStr func(...string) string) ternfe.ToolPresentation {
	title := "Edit"
	if name == "write" {
		title = "Write"
	}
	path := argStr("file_path", "path", "file")
	diffText := ""
	if tool.Diff != nil {
		if path == "" && strings.TrimSpace(tool.Diff.Path) != "" {
			path = strings.TrimSpace(tool.Diff.Path)
		}
		diffText = tool.Diff.Text
	}
	if strings.TrimSpace(diffText) != "" {
		added, removed := countDiffChanges(diffText)
		props := map[string]any{
			"text": diffText,
			"mode": "unified",
		}
		if path != "" {
			props["path"] = path
			if lang := dshLangFromPath(path); lang != "" && lang != "text" {
				props["lang"] = lang
			}
		}
		var meta []any
		if added > 0 || removed > 0 {
			meta = append(meta, fmt.Sprintf("+%d -%d", added, removed))
		}
		if tool.Elapsed > 0 {
			meta = append(meta, formatDSHDuration(tool.Elapsed))
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindDiff,
			Role:       "dsh.tool.diff",
			Title:      title,
			Target:     path,
			TargetKind: "path",
			Badges:     dshToolStatusBadges(tool.Status),
			Meta:       meta,
			Props:      props,
		}
	}

	var body []tern.WireNode
	if strings.TrimSpace(tool.Output) != "" {
		body = append(body, tern.WireNode{
			ID: id + ".out",
			K:  tern.KindCode,
			P: map[string]any{
				"text": tool.Output,
				"lang": "text",
			},
		})
	}
	return ternfe.ToolPresentation{
		Kind:       tern.KindTool,
		Role:       "dsh.tool.diff",
		Title:      title,
		Target:     path,
		TargetKind: "path",
		Body:       body,
	}
}

type dshJobListPayload struct {
	Jobs []struct {
		ID       string `json:"id"`
		Command  string `json:"command"`
		Status   string `json:"status"`
		ExitCode int    `json:"exitCode"`
	} `json:"jobs"`
	Active int `json:"active"`
	Total  int `json:"total"`
}

func mapDSHJobListTool(id string, tool fe.ToolCard) ternfe.ToolPresentation {
	var payload dshJobListPayload
	if strings.TrimSpace(tool.Output) != "" && json.Unmarshal([]byte(tool.Output), &payload) == nil && len(payload.Jobs) > 0 {
		rows := make([]any, 0, len(payload.Jobs))
		for _, j := range payload.Jobs {
			rows = append(rows, map[string]any{
				"id": "job-" + j.ID,
				"cells": map[string]any{
					"id":      j.ID,
					"command": oneLineDSH(j.Command),
					"status":  j.Status,
				},
			})
		}
		tableNode := tern.WireNode{
			ID: id + ".jobs",
			K:  tern.KindTable,
			P: map[string]any{
				"role": "dsh.jobs.table",
				"cols": []any{
					map[string]any{"id": "id", "head": "ID", "mono": true},
					map[string]any{"id": "command", "head": "Command", "grow": 1},
					map[string]any{"id": "status", "head": "Status"},
				},
				"rows": rows,
			},
		}
		return ternfe.ToolPresentation{
			Kind:       tern.KindTool,
			Role:       "dsh.tool.job_list",
			Title:      "List background jobs",
			Target:     fmt.Sprintf("%d active / %d total", payload.Active, payload.Total),
			TargetKind: "text",
			Body:       []tern.WireNode{tableNode},
		}
	}

	var body []tern.WireNode
	if strings.TrimSpace(tool.Output) != "" {
		body = append(body, tern.WireNode{
			ID: id + ".out",
			K:  tern.KindCode,
			P:  map[string]any{"text": tool.Output, "lang": "text"},
		})
	}
	return ternfe.ToolPresentation{
		Kind:       tern.KindTool,
		Role:       "dsh.tool.job_list",
		Title:      "List background jobs",
		TargetKind: "text",
		Body:       body,
	}
}

func mapDSHTodoTool(_ string, tool fe.ToolCard) ternfe.ToolPresentation {
	var items []any
	done := 0
	if tool.Arguments != nil {
		if rawTodos, ok := tool.Arguments["todos"].([]any); ok {
			for i, raw := range rawTodos {
				m, ok := raw.(map[string]any)
				if !ok {
					continue
				}
				content, _ := m["content"].(string)
				if content == "" {
					content, _ = m["text"].(string)
				}
				if strings.TrimSpace(content) == "" {
					continue
				}
				st, _ := m["status"].(string)
				todoStatus := dshTodoStatus(st)
				if todoStatus == string(ui.TodoDone) {
					done++
				}
				items = append(items, map[string]any{
					"id":     fmt.Sprintf("todo-%d", i),
					"text":   strings.TrimSpace(content),
					"status": todoStatus,
				})
			}
		}
	}
	if len(items) > 0 {
		return ternfe.ToolPresentation{
			Kind:   tern.KindChecklist,
			Role:   "dsh.tool.todo",
			Title:  "Update to-do list",
			Badges: dshToolStatusBadges(tool.Status),
			Props: map[string]any{
				"mode": string(ui.ChecklistFull),
				"phases": []any{
					map[string]any{
						"id":    "todos",
						"title": fmt.Sprintf("Update to-do list (%d/%d)", done, len(items)),
						"items": items,
					},
				},
			},
		}
	}
	return ternfe.ToolPresentation{
		Kind:  tern.KindTool,
		Role:  "dsh.tool.todo",
		Title: "Update to-do list",
	}
}

func dshTodoStatus(status string) string {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "completed", "done":
		return string(ui.TodoDone)
	case "in_progress", "in-progress", "active", "running":
		return string(ui.TodoActive)
	case "cancelled", "skipped":
		return string(ui.TodoDropped)
	default:
		return string(ui.TodoPending)
	}
}

func mapDSHSubagentTool(id, name string, tool fe.ToolCard, argStr func(...string) string) ternfe.ToolPresentation {
	title := "Create subagent"
	switch name {
	case "subagent_fork":
		title = "Fork subagent"
	case "spawn_teammate":
		title = "Create teammate"
	}
	agentName := argStr("name", "preset", "agent")
	if agentName == "" {
		agentName = title
	}
	task := oneLineDSH(argStr("description", "prompt", "task"))
	status := "done"
	switch tool.Status {
	case fe.ToolPending, fe.ToolRunning:
		status = "running"
	case fe.ToolError:
		status = "error"
	case fe.ToolCancelled:
		status = "cancelled"
	}
	props := map[string]any{
		"name":   agentName,
		"task":   task,
		"status": status,
	}
	var body []tern.WireNode
	if strings.TrimSpace(tool.Output) != "" {
		body = append(body, tern.WireNode{
			ID: id + ".out",
			K:  tern.KindMd,
			P:  map[string]any{"text": tool.Output},
		})
	}
	return ternfe.ToolPresentation{
		Kind:   tern.KindAgent,
		Role:   "dsh.tool.subagent",
		Title:  title,
		Target: task,
		Badges: dshToolStatusBadges(tool.Status),
		Props:  props,
		Body:   body,
	}
}

// dshToolActivity classifies read-only inspection calls into upstream DSH
// activity categories (packages/client/ui-tool/src/client/tool/models/sub-call-activity.ts):
// "read" ("Read file") and "search" ("Find text").
func dshToolActivity(tool fe.ToolCard) (activity, title, target string, ok bool) {
	name := strings.ToLower(strings.TrimSpace(tool.Name))
	argStr := func(keys ...string) string {
		if tool.Arguments == nil {
			return ""
		}
		for _, k := range keys {
			if v, ok := tool.Arguments[k].(string); ok && strings.TrimSpace(v) != "" {
				return strings.TrimSpace(v)
			}
		}
		return ""
	}
	switch name {
	case "read", "read_file", "read_image", "ls":
		return "read", "Read file", argStr("file_path", "path", "file"), true
	case "grep", "glob", "find", "search", "lsp":
		return "search", "Find text", argStr("pattern", "query", "path"), true
	default:
		return "", "", "", false
	}
}

// dshToolGrouper folds consecutive read or search calls into a single activity
// summary node matching upstream DSH's ProgramCallRow activity labels
// ("Read file ×N", "Find text ×N").
func dshToolGrouper() *ternfe.ToolGrouper {
	return &ternfe.ToolGrouper{
		Match: func(tool fe.ToolCard) (string, bool) {
			act, _, _, ok := dshToolActivity(tool)
			return act, ok
		},
		MinRun: 2,
		Build: func(leaderID, key string, entries []ternfe.ToolGroupEntry) (tern.WireNode, bool) {
			if len(entries) < 2 {
				return tern.WireNode{}, false
			}
			active := false
			hasErr := false
			body := make([]tern.WireNode, 0, len(entries))
			activityTitle := "Read file"
			if key == "search" {
				activityTitle = "Find text"
			}
			for i, e := range entries {
				if e.Tool.Status == fe.ToolRunning || e.Tool.Status == fe.ToolPending {
					active = true
				}
				if e.Tool.Status == fe.ToolError {
					hasErr = true
				}
				_, _, target, _ := dshToolActivity(e.Tool)
				label := strings.TrimSpace(e.Tool.Name)
				if label == "" {
					label = key
				}
				spans := []any{map[string]any{"t": label, "s": "accent"}}
				if target != "" {
					spans = append(spans, map[string]any{"t": " " + target, "s": "mono"})
				}
				body = append(body, tern.WireNode{
					ID: fmt.Sprintf("%s.m%d", leaderID, i),
					K:  tern.KindText,
					P:  map[string]any{"spans": spans},
				})
			}
			status := string(fe.ToolDone)
			badge := map[string]any{"text": "done", "tone": "success"}
			if active {
				status = string(fe.ToolRunning)
				badge = map[string]any{"text": "running", "tone": "info"}
			} else if hasErr {
				status = string(fe.ToolError)
				badge = map[string]any{"text": "error", "tone": "error"}
			}
			return tern.WireNode{
				ID: leaderID,
				K:  tern.KindTool,
				P: map[string]any{
					"role":        "dsh.group." + key,
					"name":        key,
					"title":       fmt.Sprintf("%s ×%d", activityTitle, len(entries)),
					"target":      fmt.Sprintf("%d calls", len(entries)),
					"targetKind":  "text",
					"status":      status,
					"badges":      []any{badge},
					"collapsible": true,
					"collapsed":   true,
				},
				C: body,
			}, true
		},
	}
}

// parseDSHStateFromFooter extracts DSHState from Footer.ExtensionStatuses
// ("dsh-state:<json>").
func parseDSHStateFromFooter(footer fe.Footer) (DSHState, bool) {
	for _, raw := range footer.ExtensionStatuses {
		plain := strings.TrimSpace(tui.StripTerminalSequences(raw))
		if idx := strings.Index(plain, dshStatePrefix); idx >= 0 {
			payload := strings.TrimSpace(plain[idx+len(dshStatePrefix):])
			var parsed DSHState
			if err := json.Unmarshal([]byte(payload), &parsed); err == nil {
				return parsed, true
			}
		}
	}
	return DSHState{}, false
}

// dshSideRegionNodes builds pig-dsh's right-hand status rail in Tern's layer
// when the pane is wide enough (>= 100 cols) and footer/state is present.
// Mirrors the ANSI DockKit & header status fields strictly from real DSHState
// and fe.Footer data.
func dshSideRegionNodes(ctx ternfe.SideRegionContext, uiState *dshNativeUIState) []tern.Element {
	if !ctx.HasFooter || ctx.Cols < 100 {
		return nil
	}
	f := ctx.Footer
	st, hasState := parseDSHStateFromFooter(f)
	if hasState && uiState != nil {
		uiState.updateState(st)
	} else if !hasState && uiState != nil {
		st, hasState = uiState.cachedState()
	}

	model := strings.TrimSpace(st.Model)
	if model == "" {
		model = strings.TrimSpace(f.Model)
	}
	cwd := strings.TrimSpace(st.Cwd)
	if cwd == "" {
		cwd = strings.TrimSpace(f.Cwd)
	}
	branch := strings.TrimSpace(st.GitBranch)
	if branch == "" {
		branch = strings.TrimSpace(f.GitBranch)
	}

	var pairs []ui.Pair
	if hasState && strings.TrimSpace(st.ProfileName) != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Profile"), V: ui.Spans(ui.Span{T: st.ProfileName, S: "mono"})})
	}
	if hasState && strings.TrimSpace(st.Preset) != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Preset"), V: ui.Spans(ui.Span{T: st.Preset, S: "accent"})})
	}
	if hasState && strings.TrimSpace(st.Permission) != "" {
		permText := dshPermissionBadgeText(st.Permission, st.PlanMode)
		pairs = append(pairs, ui.Pair{K: ui.T("Policy"), V: ui.Spans(ui.Span{T: permText, S: dshPermissionSpanStyle(st.Permission, st.PlanMode)})})
	}
	if hasState && st.PlanMode && strings.TrimSpace(st.PlanFocus) != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Plan focus"), V: ui.T(oneLineDSH(st.PlanFocus))})
	}
	if model != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Model"), V: ui.Spans(ui.Span{T: model, S: "accent"})})
	}
	if cwd != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Dir"), V: ui.Spans(ui.Span{T: shortPath(cwd), S: "mono"})})
	}
	if branch != "" {
		br := branch
		if hasState && st.GitDirty {
			br += "*"
		}
		pairs = append(pairs, ui.Pair{K: ui.T("Branch"), V: ui.Spans(ui.Span{T: br, S: "mono"})})
	}
	if hasState {
		pairs = append(pairs, ui.Pair{
			K: ui.T("Jobs"),
			V: ui.T(fmt.Sprintf("%d active / %d total", st.ActiveJobs, st.TotalJobs)),
		})
		pairs = append(pairs, ui.Pair{
			K: ui.T("Plugins"),
			V: ui.T(strconv.Itoa(st.PluginsCount)),
		})
	}
	if hasState && strings.TrimSpace(st.LinkedSession) != "" {
		pairs = append(pairs, ui.Pair{K: ui.T("Takeover"), V: ui.Spans(ui.Span{T: st.LinkedSession, S: "mono"})})
	}
	if ctx.Working {
		pairs = append(pairs, ui.Pair{K: ui.T("Status"), V: ui.Spans(ui.Span{T: "working", S: "warning"})})
	}

	if len(pairs) == 0 {
		return nil
	}
	els := []tern.Element{
		ui.KV{
			Common: ui.Common{Key: "status", Role: "dsh.sidebar.status"},
			Items:  pairs,
		},
	}

	// Context usage meter from PiG's real Footer.ContextUsage.
	if !f.ContextUsage.Unknown && f.ContextUsage.ContextWindow > 0 {
		usedPct := math.Max(0, math.Min(100, f.ContextUsage.Percent))
		leftPct := math.Max(0, 100-usedPct)
		val := usedPct / 100.0
		warnAt, badAt := 0.70, 0.90
		els = append(els, ui.Meter{
			Common:     ui.Common{Key: "context", Role: "dsh.sidebar.context"},
			Value:      &val,
			Style:      ui.MeterBlocks,
			Steps:      10,
			Thresholds: &ui.Thresholds{Warn: &warnAt, Bad: &badAt},
			Label:      ui.T(fmt.Sprintf("%.0f%% context left", leftPct)),
			Total:      ui.T(fmt.Sprintf("%.0f%% used", usedPct)),
		})
	}

	// GoalBar card when DSHState.Goal.Objective is set.
	if hasState && strings.TrimSpace(st.Goal.Objective) != "" {
		goalStatus := nonEmpty(st.Goal.Status, "active")
		goalTone := ui.ToneSuccess
		if goalStatus == "paused" {
			goalTone = ui.ToneWarning
		}
		goalChildren := []tern.Element{
			ui.Text{
				Common: ui.Common{Key: "obj"},
				Text:   strings.TrimSpace(st.Goal.Objective),
			},
		}
		if ts := strings.TrimSpace(st.Goal.UpdatedAt); ts != "" {
			goalChildren = append(goalChildren, ui.Text{
				Common: ui.Common{Key: "ts"},
				Spans:  []ui.Span{{T: ts, S: "dim"}},
			})
		}
		els = append(els, ui.Card{
			Common:   ui.Common{Key: "goal", Role: "dsh.sidebar.goal", Tone: goalTone},
			Head:     ui.T("GoalBar [" + goalStatus + "]"),
			Children: goalChildren,
		})
	}

	// Discovered sessions table when DSHState.Sessions is populated.
	if hasState && len(st.Sessions) > 0 {
		limit := min(len(st.Sessions), 6)
		rows := make([]ui.TableRow, 0, limit)
		for i := range limit {
			sess := st.Sessions[i]
			title := nonEmpty(sess.Title, sess.ID)
			if sess.Active {
				title = "● " + title
			}
			rows = append(rows, ui.TableRow{
				ID: fmt.Sprintf("sess-%d", i),
				Cells: map[string]ui.Cell{
					"src":   ui.T(nonEmpty(sess.Source, "dsh")),
					"title": ui.T(oneLineDSH(title)),
				},
			})
		}
		els = append(els, ui.Table{
			Common: ui.Common{Key: "sessions", Role: "dsh.sidebar.sessions"},
			Cols: []ui.Column{
				{ID: "src", Head: ui.T("Src"), Mono: true},
				{ID: "title", Head: ui.T("Session"), Grow: 1},
			},
			Rows: rows,
		})
	}

	// Warnings list when DSHState.Warnings is non-empty.
	if hasState && len(st.Warnings) > 0 {
		warnPairs := make([]ui.Pair, 0, len(st.Warnings))
		for i, w := range st.Warnings {
			warnPairs = append(warnPairs, ui.Pair{
				K: ui.T(strconv.Itoa(i + 1)),
				V: ui.Spans(ui.Span{T: oneLineDSH(w), S: "warning"}),
			})
		}
		els = append(els, ui.KV{
			Common: ui.Common{Key: "warnings", Role: "dsh.sidebar.warnings"},
			Items:  warnPairs,
		})
	}

	return els
}

// dshDockHeaderNodes renders DSH's GoalBar banner and/or Plan Mode badge
// directly above the native editor in RegionDock when active in DSHState.
func dshDockHeaderNodes(ctx ternfe.DockHeaderContext, uiState *dshNativeUIState) []tern.Element {
	var st DSHState
	hasState := false
	if ctx.HasFooter {
		st, hasState = parseDSHStateFromFooter(ctx.Footer)
	}
	if !hasState && uiState != nil {
		st, hasState = uiState.cachedState()
	}
	if !hasState {
		return nil
	}

	var els []tern.Element
	if obj := strings.TrimSpace(st.Goal.Objective); obj != "" {
		status := nonEmpty(st.Goal.Status, "active")
		tone := ui.ToneSuccess
		if status == "paused" {
			tone = ui.ToneWarning
		}
		els = append(els, ui.Row{
			Common: ui.Common{Key: "goal", Role: "dsh.dock.goal"},
			Children: []tern.Element{
				ui.Badge{Common: ui.Common{Key: "b", Tone: tone}, Text: "GOAL [" + status + "]"},
				ui.Text{
					Common: ui.Common{Key: "obj"},
					Text:   oneLineDSH(obj),
				},
			},
		})
	}

	if st.PlanMode {
		planChildren := []tern.Element{
			ui.Badge{Common: ui.Common{Key: "b", Tone: ui.ToneAccent}, Text: "PLAN:" + nonEmpty(st.Permission, "read-only")},
		}
		if focus := strings.TrimSpace(st.PlanFocus); focus != "" {
			planChildren = append(planChildren, ui.Text{
				Common: ui.Common{Key: "focus"},
				Spans:  []ui.Span{{T: oneLineDSH(focus), S: "muted"}},
			})
		}
		planChildren = append(planChildren, ui.Text{
			Common: ui.Common{Key: "hint"},
			Spans:  []ui.Span{{T: "/plan off · shift+tab policy", S: "dim"}},
		})
		els = append(els, ui.Row{
			Common:   ui.Common{Key: "plan", Role: "dsh.dock.plan"},
			Children: planChildren,
		})
	}

	return els
}

// dshWorkingRenderer draws pig-dsh's working row with braille spinner, elapsed
// timer, and interruptible Stop button wired to Env.Interrupt.
func dshWorkingRenderer(ctx ternfe.WorkingContext) (tern.Element, bool) {
	msg := strings.TrimSpace(ctx.Working.Message)
	if msg == "" {
		msg = "Working"
	}
	children := []tern.Element{
		ui.Spinner{
			Common: ui.Common{Key: "spin", Role: "dsh.working.spinner"},
			Style:  ui.SpinnerBraille,
			Label:  ui.T(msg),
		},
	}
	if !ctx.StartedAt.IsZero() {
		children = append(children, ui.Elapsed{
			Common: ui.Common{Key: "elapsed", Role: "dsh.working.elapsed"},
			Format: ui.ElapsedShort,
		})
	}
	if ctx.Interrupt != nil {
		interrupt := ctx.Interrupt
		children = append(children, ui.Button{
			Common: ui.Common{
				Key:     "stop",
				Role:    "dsh.working.stop",
				Tone:    ui.ToneError,
				OnClick: func(*tern.Action) { interrupt() },
			},
			Text: "Stop",
			Keys: []string{"escape"},
		})
	}
	return ui.Row{
		Common:   ui.Common{Key: ctx.ID, Role: "dsh.working"},
		Children: children,
	}, true
}

// dshTurnReceipt renders a concise post-turn receipt in the dock once idle
// (model, preset/permission, duration, context left).
func dshTurnReceipt(ctx ternfe.TurnReceiptContext, uiState *dshNativeUIState) (tern.Element, bool) {
	var spans []ui.Span
	appendSep := func() {
		if len(spans) > 0 {
			spans = append(spans, ui.Span{T: " · ", S: "dim"})
		}
	}
	var st DSHState
	hasState := false
	var model string
	if ctx.HasFooter {
		st, hasState = parseDSHStateFromFooter(ctx.Footer)
		model = strings.TrimSpace(st.Model)
		if model == "" {
			model = strings.TrimSpace(ctx.Footer.Model)
		}
	}
	if !hasState && uiState != nil {
		st, hasState = uiState.cachedState()
		if model == "" {
			model = strings.TrimSpace(st.Model)
		}
	}
	if model != "" {
		spans = append(spans, ui.Span{T: model, S: "accent"})
	}
	if hasState && strings.TrimSpace(st.Preset) != "" {
		appendSep()
		spans = append(spans, ui.Span{T: "preset:" + st.Preset, S: "muted"})
	}
	if ctx.Duration > 0 {
		appendSep()
		spans = append(spans, ui.Span{T: formatDSHDuration(ctx.Duration), S: "muted"})
	}
	if ctx.HasFooter && !ctx.Footer.ContextUsage.Unknown && ctx.Footer.ContextUsage.ContextWindow > 0 {
		leftPct := math.Max(0, 100-ctx.Footer.ContextUsage.Percent)
		appendSep()
		spans = append(spans, ui.Span{T: fmt.Sprintf("%.0f%% context left", leftPct), S: "muted"})
	}
	if len(spans) == 0 {
		return nil, false
	}
	return ui.Text{
		Common: ui.Common{Key: "receipt", Role: "dsh.receipt"},
		Spans:  spans,
	}, true
}

// dshFormCardBuild draws DSH's approval / single-choice question card with
// numbered choices (1..N) and Esc cancel when the form has a single select or
// radio field. Multi-field or free-text forms fall back to pig-tern's built-in
// form card.
func dshFormCardBuild(ctx ternfe.FormCardContext) (tern.WireNode, bool) {
	choiceField, desc, ok := findDSHChoiceField(ctx.Card)
	if !ok {
		return tern.WireNode{}, false
	}
	title := strings.TrimSpace(ctx.Card.Title)
	if title == "" {
		title = "DSH Approval"
	}
	children := make([]tern.WireNode, 0, len(choiceField.Options)+2)
	if desc != "" {
		children = append(children, tern.WireNode{
			ID: ctx.ID + ".desc",
			K:  tern.KindText,
			P:  map[string]any{"spans": []any{map[string]any{"t": desc, "s": "muted"}}},
		})
	}
	for i, opt := range choiceField.Options {
		num := i + 1
		label := fmt.Sprintf("%d. %s", num, opt.Label)
		tone := ""
		lower := strings.ToLower(opt.Label)
		switch {
		case strings.HasPrefix(lower, "no") || strings.Contains(lower, "deny") || strings.Contains(lower, "reject") || strings.Contains(lower, "cancel"):
			tone = string(ui.ToneError)
		case num == 1 || strings.Contains(lower, "allow") || strings.Contains(lower, "approve"):
			tone = string(ui.ToneAccent)
		}
		p := map[string]any{
			"role":    "dsh.approval.choice",
			"text":    label,
			"actions": map[string]any{"click": fmt.Sprintf("dsh.pick.%d", i)},
			"keys":    []any{strconv.Itoa(num)},
		}
		if tone != "" {
			p["tone"] = tone
		}
		if opt.Description != "" {
			p["title"] = opt.Description
		}
		children = append(children, tern.WireNode{
			ID: fmt.Sprintf("%s.choice.%d", ctx.ID, i),
			K:  tern.KindButton,
			P:  p,
		})
	}
	children = append(children, tern.WireNode{
		ID: ctx.ID + ".cancel",
		K:  tern.KindButton,
		P: map[string]any{
			"role":    "dsh.approval.cancel",
			"text":    "Esc · Cancel",
			"variant": string(ui.ButtonQuiet),
			"actions": map[string]any{"click": "form.cancel"},
			"keys":    []any{"escape"},
		},
	})
	return tern.WireNode{
		ID: ctx.ID,
		K:  tern.KindCard,
		P: map[string]any{
			"role": "dsh.approval",
			"head": title,
			"tone": string(ui.ToneWarning),
		},
		C: children,
	}, true
}

func dshFormCardAction(ctx ternfe.FormCardContext, ev *tern.Action) {
	if ev == nil || !strings.HasPrefix(ev.Act, "dsh.pick.") {
		return
	}
	idx, err := strconv.Atoi(strings.TrimPrefix(ev.Act, "dsh.pick."))
	if err != nil || idx < 0 {
		return
	}
	choiceField, _, ok := findDSHChoiceField(ctx.Card)
	if !ok || idx >= len(choiceField.Options) {
		return
	}
	values := make(map[string]any, len(ctx.Values)+1)
	for k, v := range ctx.Values {
		values[k] = v
	}
	values[choiceField.ID] = choiceField.Options[idx].Value
	ctx.Submit(true, values, ctx.Notes)
}

func findDSHChoiceField(card fe.FormCard) (fe.FormField, string, bool) {
	var fields []fe.FormField
	var desc string
	for _, sec := range card.Sections {
		if desc == "" && strings.TrimSpace(sec.Description) != "" {
			desc = strings.TrimSpace(sec.Description)
		}
		fields = append(fields, sec.Fields...)
	}
	if len(fields) != 1 {
		return fe.FormField{}, "", false
	}
	f := fields[0]
	if (f.Kind != "select" && f.Kind != "radio") || len(f.Options) == 0 {
		return fe.FormField{}, "", false
	}
	if desc == "" {
		desc = strings.TrimSpace(f.Description)
	}
	return f, desc, true
}

// dshToastMapper renders informational compaction notices as a native KindRule
// divider. Warnings and errors (a failed compaction) stay toasts so their
// severity is not lost.
func dshToastMapper(id string, toast fe.Toast) (tern.WireNode, bool) {
	if toast.Level == fe.ToastWarning || toast.Level == fe.ToastError {
		return tern.WireNode{}, false
	}
	text := strings.TrimSpace(tui.StripTerminalSequences(toast.Text))
	if text == "" && len(toast.Lines) > 0 {
		text = strings.TrimSpace(tui.StripTerminalSequences(strings.Join(toast.Lines, " ")))
	}
	if strings.Contains(strings.ToLower(text), "compact") {
		return tern.WireNode{
			ID: id,
			K:  tern.KindRule,
			P: map[string]any{
				"role":  "dsh.compaction",
				"label": text,
			},
		}, true
	}
	return tern.WireNode{}, false
}

// dshAssistantTurnFooter appends a concise per-turn footer (model · preset ·
// duration) to settled assistant turns in RegionMain.
func dshAssistantTurnFooter(ctx ternfe.AssistantTurnContext, uiState *dshNativeUIState) (tern.WireNode, bool) {
	if ctx.Turn.Streaming {
		return tern.WireNode{}, false
	}
	var spans []any
	addSep := func() {
		if len(spans) > 0 {
			spans = append(spans, map[string]any{"t": " · ", "s": "dim"})
		}
	}
	var st DSHState
	hasState := false
	var model string
	if ctx.HasFooter {
		st, hasState = parseDSHStateFromFooter(ctx.Footer)
		model = strings.TrimSpace(st.Model)
		if model == "" {
			model = strings.TrimSpace(ctx.Footer.Model)
		}
	}
	if !hasState && uiState != nil {
		st, hasState = uiState.cachedState()
		if model == "" {
			model = strings.TrimSpace(st.Model)
		}
	}
	if model != "" {
		spans = append(spans, map[string]any{"t": model, "s": "accent"})
	}
	if hasState && strings.TrimSpace(st.Preset) != "" {
		addSep()
		spans = append(spans, map[string]any{"t": st.Preset, "s": "muted"})
	}
	if ctx.Turn.TurnUsage != nil && ctx.Turn.TurnUsage.Duration > 0 {
		addSep()
		spans = append(spans, map[string]any{"t": formatDSHDuration(ctx.Turn.TurnUsage.Duration), "s": "muted"})
	}
	if len(spans) == 0 {
		return tern.WireNode{}, false
	}
	return tern.WireNode{
		ID: ctx.ID + ".footer",
		K:  tern.KindText,
		P: map[string]any{
			"role":  "dsh.turn.footer",
			"spans": spans,
		},
	}, true
}

// dshFooterFilter strips the machine-readable "dsh-state:" JSON entry from
// Footer.ExtensionStatuses before pig-tern renders the bottom status strip,
// caching the decoded DSHState and substituting concise human-readable status
// badges (permission/plan, preset, jobs, plugins).
func dshFooterFilter(f fe.Footer, uiState *dshNativeUIState) fe.Footer {
	if len(f.ExtensionStatuses) == 0 {
		return f
	}
	cleaned := make([]string, 0, len(f.ExtensionStatuses)+1)
	var parsedState *DSHState
	for _, raw := range f.ExtensionStatuses {
		plain := strings.TrimSpace(tui.StripTerminalSequences(raw))
		if idx := strings.Index(plain, dshStatePrefix); idx >= 0 {
			payload := strings.TrimSpace(plain[idx+len(dshStatePrefix):])
			var st DSHState
			if err := json.Unmarshal([]byte(payload), &st); err == nil {
				parsedState = &st
				if uiState != nil {
					uiState.updateState(st)
				}
			}
			continue
		}
		if plain != "" {
			cleaned = append(cleaned, raw)
		}
	}
	if parsedState != nil {
		summary := fmt.Sprintf("%s · preset:%s · jobs:%d · plugins:%d",
			dshPermissionBadgeText(parsedState.Permission, parsedState.PlanMode),
			nonEmpty(parsedState.Preset, "standard"),
			parsedState.ActiveJobs,
			parsedState.PluginsCount,
		)
		cleaned = append([]string{summary}, cleaned...)
	}
	f.ExtensionStatuses = cleaned
	return f
}

// dshDockLinesMapper omits any dock fe.Lines widget that carries raw
// "dsh-state:" machine markers so they can never leak into a Tern surface.
func dshDockLinesMapper(ctx ternfe.DockLinesContext) ([]tern.Element, bool) {
	for _, raw := range ctx.Lines.Lines {
		plain := tui.StripTerminalSequences(raw)
		if strings.Contains(plain, dshStatePrefix) {
			return nil, true
		}
	}
	return nil, false
}

// dshOverlayMapper maps non-View capturing overlays in RegionOverlay to a
// native Tern modal overlay with Confirm (Enter) and Close (Esc) buttons wired
// to OverlayContext.Confirm / OverlayContext.Dismiss (PiG >= 50547432fc).
// NonCapturing overlays keep pig-tern's default passive overlay card so no
// ignored actions are ever emitted.
func dshOverlayMapper(ctx ternfe.OverlayContext) (tern.Element, bool) {
	if ctx.Overlay.NonCapturing {
		return nil, false
	}

	anchor := ui.AnchorCenter
	switch {
	case strings.HasPrefix(ctx.Overlay.Anchor, "top"):
		anchor = ui.AnchorTop
	case strings.HasPrefix(ctx.Overlay.Anchor, "bottom"):
		anchor = ui.AnchorBottom
	}

	size := ui.SizeMD
	if ctx.Overlay.Fullscreen {
		size = ui.SizeFull
	} else if ctx.Overlay.Width >= 72 {
		size = ui.SizeLG
	} else if ctx.Overlay.Width > 0 && ctx.Overlay.Width <= 40 {
		size = ui.SizeSM
	}

	var lines []string
	for _, raw := range ctx.Overlay.Lines {
		plain := strings.TrimRight(tui.StripTerminalSequences(raw), " \t")
		if strings.Contains(plain, dshStatePrefix) {
			continue
		}
		lines = append(lines, plain)
	}

	head := "Dialog"
	bodyStart := 0
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if trimmed == "" {
			continue
		}
		head = oneLineDSH(trimmed)
		bodyStart = i + 1
		break
	}
	bodyText := strings.TrimSpace(strings.Join(lines[bodyStart:], "\n"))

	var children []tern.Element
	if bodyText != "" {
		children = append(children, ui.Scroll{
			Common: ui.Common{Key: "scroll"},
			Bar:    ui.BarAuto,
			Children: []tern.Element{
				ui.Code{
					Common: ui.Common{Key: "body", Role: "dsh.overlay.body"},
					Lang:   "text",
					Text:   bodyText,
					Wrap:   true,
				},
			},
		})
	}

	var buttons []tern.Element
	if ctx.Confirm != nil {
		confirm := ctx.Confirm
		buttons = append(buttons, ui.Button{
			Common: ui.Common{
				Key:     "confirm",
				Role:    "dsh.overlay.confirm",
				Tone:    ui.ToneAccent,
				OnClick: func(*tern.Action) { confirm() },
			},
			Text: "Confirm",
			Keys: []string{"enter"},
			Size: ui.SizeSM,
		})
	}
	if ctx.Dismiss != nil {
		dismiss := ctx.Dismiss
		buttons = append(buttons, ui.Button{
			Common: ui.Common{
				Key:     "close",
				Role:    "dsh.overlay.close",
				OnClick: func(*tern.Action) { dismiss() },
			},
			Text:    "Close",
			Keys:    []string{"escape"},
			Variant: ui.ButtonQuiet,
			Size:    ui.SizeSM,
		})
	}
	if len(buttons) > 0 {
		children = append(children, ui.Row{
			Common:  ui.Common{Key: "foot", Role: "dsh.overlay.actions"},
			Align:   ui.AlignCenter,
			Justify: ui.JustifyBetween,
			Children: []tern.Element{
				ui.Text{
					Common: ui.Common{Key: "hint", Role: "dsh.overlay.hint"},
					Spans:  []ui.Span{{T: "Enter confirm · Esc close", S: "dim"}},
				},
				ui.Row{
					Common:   ui.Common{Key: "btns"},
					Gap:      ui.GapSM,
					Children: buttons,
				},
			},
		})
	}

	return ui.Overlay{
		Common:   ui.Common{Key: ctx.ID, Role: "dsh.overlay"},
		Modal:    true,
		Anchor:   anchor,
		Size:     size,
		Head:     ui.T(head),
		Children: children,
	}, true
}

func dshPermissionBadgeText(perm string, planMode bool) string {
	p := nonEmpty(perm, "workspace-write")
	if planMode {
		return "[PLAN:" + p + "]"
	}
	return "[" + p + "]"
}

func dshPermissionSpanStyle(perm string, planMode bool) string {
	if planMode {
		return "accent"
	}
	switch strings.ToLower(strings.TrimSpace(perm)) {
	case "danger-full-access":
		return "error"
	case "read-only":
		return "warning"
	default:
		return "success"
	}
}

func dshToolStatusBadges(status fe.ToolStatus) []any {
	switch status {
	case fe.ToolDone:
		return []any{map[string]any{"text": "done", "tone": "success"}}
	case fe.ToolError:
		return []any{map[string]any{"text": "error", "tone": "error"}}
	case fe.ToolCancelled:
		return []any{map[string]any{"text": "stopped", "tone": "warning"}}
	default:
		return []any{map[string]any{"text": "running", "tone": "info"}}
	}
}

func dshArgInt(args map[string]any, key string) (int, bool) {
	if args == nil {
		return 0, false
	}
	switch v := args[key].(type) {
	case int:
		return v, true
	case int64:
		return int(v), true
	case float64:
		return int(v), true
	default:
		return 0, false
	}
}

func oneLineDSH(s string) string {
	s = strings.TrimSpace(s)
	if idx := strings.IndexAny(s, "\r\n"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	return s
}

func formatDSHDuration(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	if d < time.Minute {
		return fmt.Sprintf("%.1fs", d.Seconds())
	}
	mins := int(d / time.Minute)
	secs := int((d % time.Minute) / time.Second)
	return fmt.Sprintf("%dm%02ds", mins, secs)
}

func dshLangFromPath(p string) string {
	switch strings.ToLower(filepath.Ext(p)) {
	case ".go":
		return "go"
	case ".ts", ".tsx":
		return "typescript"
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".py":
		return "python"
	case ".rs":
		return "rust"
	case ".json":
		return "json"
	case ".yaml", ".yml":
		return "yaml"
	case ".md":
		return "markdown"
	case ".sh", ".bash", ".zsh":
		return "bash"
	case ".ps1":
		return "powershell"
	case ".css":
		return "css"
	case ".html":
		return "html"
	case ".toml":
		return "toml"
	case ".sql":
		return "sql"
	default:
		return "text"
	}
}
