# `pig-dsh`

Unofficial Go port of [DeepSeek Harness (`dsh`)](https://github.com/deepseek-ai/deepseek-harness) (MIT, upstream commit `da0d9842537f4ce472691d53ad9467eaa5a0b0a8`) as a single fused [PiG](https://github.com/MichaelKinsy/PiG) v0.9.0 Piglet binary with a native D91 PiG-DSH TUI frontend and Piggy/`mygo` web+desktop bridge.

## Features
- **Cordis-Style Profile & Patch Loader (`config.go`)**: Strictly read-only drop-in support for `$DSH_HOME` (`~/.dsh`): reads `profiles/<name>/package.json`, `profiles/<name>/cordis.patch.yml`, home `cordis.patch.yml`, `.credentials.yaml`, and `.env` without mutating upstream config.
- **4 Agent Presets (`/preset`)**: `standard`, `ptc`, `minimal`, `cordis`.
- **3 Permission Presets (`/permission` & `Shift+Tab`) + Plan Mode (`/plan`)**: `read-only`, `workspace-write`, `danger-full-access`, plus read-only Plan Mode enforced on `EventToolCall`.
- **Background Job Tools (`job_list`, `job_output`, `job_kill`)**: Bounded process manager with `exec.CommandContext` and Unix/Windows process-group cleanup on shutdown.
- **Persisted GoalBar (`/goal`) & Feedback (`/feedback`)**: Workspace-local `.dsh-pig/goal.json` and `.dsh-pig/feedback.jsonl`.
- **Bidirectional DSH v4 Session Takeover (`/sessions`, `/takeover <id|unlink>`)**: Discovers plaintext `$DSH_HOME/sessions/<projectKey>/<sessionId>/session.v4.jsonl` & `session.jsonl` alongside PiG v3 sessions, translates via `ctx.NewSession` + `sdk.SetupFunc`, and writes back append-only with monotonic `seq`, `surfaceOp: "append"`, and `session.lock`.
- **Native D91 PiG-DSH TUI**: 3-region `AppFrame`-inspired layout (`>_ PiG-DSH`, toggleable `←` Sessions/Plugins rail, `GoalBar` banner, permission/preset/plan badges, `NO_COLOR=1` compliant, resize-safe).
- **Piggy / `mygo` Web & Desktop Bridge**: Standalone `cmd/pig-dsh-web` + [`docs/PIGGY-MYGO-INTEGRATION.md`](docs/PIGGY-MYGO-INTEGRATION.md).

## Verification
Verified with `pig-porter` v4.0 (`0 P0, 0 P1, 0 P2` static audit, 100% portmap parity, drop-in + E2E + live PTY frame invariants). See [`piglets/pig-dsh/PARITY.md`](piglets/pig-dsh/PARITY.md).

## Tern

When run directly inside a [Tern](https://stencil.so/tern) pane (`TERM_PROGRAM=tern` with no multiplexer such as `TMUX`, `STY`, `ZELLIJ`, or `HERDR_ENV` in between), `pig-dsh` draws natively over the Tern Surface Protocol (TSP) via `pig-tern/frontend`, and falls back transparently to its ANSI D91 frontend outside Tern or if Tern stops responding mid-run.

### What is native
- **Welcome card**: `>_ pig-dsh` header card with live profile, agent preset, permission/plan badge, and plugin count from `DSHState`.
- **Tool cards & grouping**: DSH and stock tools mapped to native TSP kinds (`shell` for `bash`/`pwsh`, `diff` for `edit`/`write`/`apply_patch`/`str_replace_editor`, `table` inside `job_list`, `checklist` for `todo_write`, `agent` for `subagent`/`subagent_fork`/`spawn_teammate`, `tool` for `read`, `read_image`, `grep`/`glob`, `job_output`, `job_kill`, `run_code`, `web_search`/`web_fetch`, `ask_user_question`, and goal tools) with upstream DSH titles; consecutive `read` or `search` calls fold into collapsible `Read file ×N` / `Find text ×N` groups.
- **Status & GoalBar**: Docked right-hand status rail (`>= 100` cols) showing profile, preset, permission/plan policy, model, directory, git branch, background job counts, plugins count, linked takeover session, context meter, GoalBar card, discovered sessions table, and warnings; active GoalBar and Plan Mode badges also dock directly above the native editor.
- **Approvals, toasts, working row, turn footer & keys**: Single-choice approval/question `FormCard` prompts render with numbered choices (`1..N`) and `Esc · Cancel`; compaction notices render as horizontal rules; working rows render a braille spinner, elapsed timer, and `Stop` button wired to `Env.Interrupt`; settled turns show a per-turn footer and post-turn receipt; `Shift+Tab` cycles permissions via `/permission cycle`. Pickers, settings, autocomplete, and Markdown transcript come from `pig-tern/frontend`.
- **Machine-marker filtering**: `dsh-state:` JSON status payloads and any dock carrier lines are stripped before rendering so raw markers never appear in Tern.

### What is not native
- **Interactive left Sessions/Plugins rail & right DockKit rail toggles** (`←`, `→`, `Ctrl+X a/d`, `?` shortcuts drawer, and in-rail session takeover via `Enter`): Tern's `SideRegion` is a single right-hand status overlay and `OnKey` cannot inspect empty-editor cursor state or open a second left-hand interactive rail; use `/sessions`, `/takeover <id>`, `/dsh-plugins`, and `/goal` directly.
- **Braille sprite watermark & global tool-expansion toggle (`Ctrl+T`/`Ctrl+O`)**: Tern renders native cards with per-card collapse/expand and uses the branded welcome card instead of an ANSI braille watermark.

### Opt-outs
- Set `PIG_TUI_NATIVE=0` (or `TERN_TSP=0`) to disable native Tern drawing and run `pig-dsh`'s ANSI D91 frontend inside Tern.
- Set `PIG_DSH_STOCK_TUI=1` to decline both the native Tern frontend and `pig-dsh`'s ANSI frontend and use PiG's stock TUI.
