# `pig-dsh` Parity Matrix

Upstream: `deepseek-ai/deepseek-harness` (`c66d0951286d8351e85186dc50d660ae2703ba4c` / `dsh-v0.4.1-alpha.1`, MIT). PiG: 1.0.0.

| Capability | Upstream Ref | Status | Implementation |
|---|---|---|---|
| Read-only `$DSH_HOME` Cordis profile & patch loader | `packages/boot/app-boot/src/profile.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`LoadDSHConfig`) |
| 3 Permission Presets + Auto (`read-only`, `workspace-write`, `danger-full-access`, `auto`) | `packages/interaction/permission-presets/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`EvaluateToolCallWithAuto`, `BuildPermissionCatalog`) |
| Auto per-response review (`requiresConfirmation`, `skipConfirmations`, fail-closed `tools.guard`) | `packages/interaction/permission-presets/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`EvaluateToolCallWithAuto`, `ShouldSkipConfirmation`) |
| Plan Mode (`/plan [off\|<message>]`) | `packages/plan/plan-mode/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/extension.go` (`cmdPlan`) |
| 4 Agent Presets (`/preset ptc\|chat\|standard\|minimal`; ptc order 1, standard legacy, minimal hidden) | `packages/bundle/web-app/presets/` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`AgentPresetSpecs`), `extension.go` (`cmdPreset`) |
| Cordis `cordis` ↔ `@deepseek-ai/cordis` alias & service key `.` ↔ `:` compatibility | `packages/boot/app-boot/src/profile.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`CanonicalCordisPackage`, `NormalizeCordisServiceKey`) |
| Auxiliary-model slots & `session-search-sqlite` config (`warmup`) | `packages/bundle/base/cordis.patch.yml` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`defaultBasePlugins`, `DSHConfig.SessionSearch`) |
| Background job `description` and foreground timeout promotion | `packages/shell/tool-bash/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/jobs.go` (`StartWithDescription`, `RunForeground`) |
| Persisted GoalBar (`/goal`) | `packages/goal/command-goal/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/goal.go` (`SaveGoal`) |
| Session Feedback (`/feedback`) | `packages/feedback/command-feedback/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/goal.go` (`AppendFeedback`) |
| Compaction Guidance (`/compact`) | `packages/compaction/command-compact/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/extension.go` (`cmdCompact`) |
| Background Job Tools (`job_list`, `job_output`, `job_kill`) | `packages/shell/tool-bash/src/index.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/jobs.go` (`NewJobManager`) |
| DSH v4 Session Discovery, `/takeover` & Append-Only Write-Back | `packages/session/session-persistence-jsonl/src/format.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/sessions.go` (`AppendDSHTurn`) |
| Cordis Plugin Roster (`/dsh-plugins`) | `packages/bundle/base/cordis.patch.yml` | PORTED | `components/pig-dsh/extensions/pig-dsh/extension.go` (`cmdPlugins`) |
| Piggy / `mygo` Web & Desktop Bridge (`/dsh-web`, `cmd/pig-dsh-web`) | `apps/cli/src/args.ts` | PORTED | `cmd/pig-dsh-web/main.go`, `docs/PIGGY-MYGO-INTEGRATION.md` |
| Native D91 PiG-DSH TUI (`AppFrame`-inspired) | `packages/client/ui-layout/src/client/AppFrame.tsx` | PORTED | `piglets/pig-dsh/frontend/frontend.go` (`Frontend`) |
| Chat Preset (`chat`) & `working-directory-context` | `packages/bundle/web-app/presets/chat.patch.yml` | PORTED | `components/pig-dsh/extensions/pig-dsh/config.go` (`PresetChat`, `NormalizeAgentPreset`) |
| DSH v4 Header Origin (`rewind`) Discovery | `packages/session/session-format/src/types.ts` | PORTED | `components/pig-dsh/extensions/pig-dsh/sessions.go` (`parseDSHSessionFile`) |
