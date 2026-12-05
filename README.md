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
