# Piggy / `mygo` Desktop & Web Workbench Integration for `pig-dsh`

`pig-dsh` is designed to run both as a standalone fused PiG v0.9.0 CLI/TUI binary (`pig-dsh`) and as a first-class harness inside **`Pi-in-Go/piggy`** (the Go multi-surface workbench built on Chord v2 + `mygo` v0.10.0).

## Architecture

```
┌──────────────────────────────────────────────────────────────────────┐
│                      Pi-in-Go/piggy Workbench                        │
│  ┌──────────────────────────────┐  ┌──────────────────────────────┐  │
│  │  Standalone / Embedded Web   │  │  Native Desktop (mygo v0.10) │  │
│  │  http://127.0.0.1:8799       │  │  shell/mygoshell (zero cgo)  │  │
│  └──────────────┬───────────────┘  └──────────────┬───────────────┘  │
│                 │ HTTP / Chord WS                 │ MemoryLinkPair   │
│                 └──────────────┬──────────────────┘                  │
│                                ▼                                     │
│                   internal/surfacehost (in-process)                  │
│                                │                                     │
│                   plugins/harness  ◄──►  pig-dsh extension           │
│                                          ├── $DSH_HOME (read-only)   │
│                                          ├── DSH v4 JSONL write-back │
│                                          ├── JobManager (job_*)      │
│                                          └── GoalBar (.dsh-pig/)     │
└──────────────────────────────────────────────────────────────────────┘
```

## Plugging `pig-dsh` into `Pi-in-Go/piggy`

1. **Harness Registration (`plugins/harness`)**:
   - Mount `components/pig-dsh/extensions/pig-dsh` as a Go extension inside Piggy's session worker harness.
   - `pig-dsh` publishes `dsh-state:<json>` (preset, permission preset, Plan Mode, GoalBar, active background jobs, Cordis plugin roster, discovered DSH v4 sessions) and enforces `/permission` + `/plan` on `EventToolCall`.
2. **In-Process Desktop Shell (`shell/mygoshell` + `internal/surfacehost`)**:
   - Keep `mygo` imports strictly isolated inside `shell/mygoshell/` with its own nested `go.mod` (zero cgo).
   - Connect the native desktop UI to the in-process Chord host over `link.MemoryLinkPair()` (`internal/surfacehost`), avoiding WebView/JS bridge overhead.
   - Map DeepSeek Harness's `AppFrame` 3-column layout directly onto `mygo v0.10.0` native primitives:
     - **Left sidebar** (Workspaces, DSH v4 + PiG v3 Sessions, Cordis Plugins) → `ui.Outline` (`OutlineState[K]`)
     - **Center timeline + GoalBar + Composer** → `ui/markdown` (streaming + `CodeLink`) + `GoalBar` header strip
     - **Right dock** (Files, Diff review, Terminal) → `ui/editor` (`DiffView` with `HunkActions`) + `plugins/terminal` (Ghostty `libghostty-vt` via `purego`, zero cgo)
   - For Windows pure-native builds, pass `-tags mygo_nowebview` and keep `golang.org/x/net v0.62.0` pinned via MVS (with `updates` omitted from `mygo.json`).
3. **Standalone Local Web Bridge (`cmd/pig-dsh-web`)**:
   - For lightweight browser inspection or embedding as a portal tab without launching the full Piggy server:
     ```bash
     go run ./cmd/pig-dsh-web --host 127.0.0.1 --port 3080
     ```
   - Matches upstream DSH `web` security policy: loopback binding by default (`127.0.0.1`), wildcard hosts (`0.0.0.0`, `::`, `*`) rejected.
   - Endpoints:
     - `GET /` — live PiG-DSH status viewer
     - `GET /api/dsh/state` — JSON snapshot of read-only `$DSH_HOME` Cordis config, GoalBar, and discovered DSH v4/PiG v3 sessions
     - `GET /healthz` — health check
