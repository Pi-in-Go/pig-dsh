<p align="center">
  <img src="https://raw.githubusercontent.com/Pi-in-Go/pig-dsh/main/assets/card.webp" alt="pig-dsh — PiG Piglet" width="100%">
</p>

<h1 align="center">pig-dsh</h1>

<p align="center">
  Unofficial Go port of DeepSeek Harness (dsh) as a fused PiG Piglet.
</p>

<p align="center">
  <a href="https://github.com/Pi-in-Go/pig-dsh/actions/workflows/ci.yml"><img src="https://github.com/Pi-in-Go/pig-dsh/actions/workflows/ci.yml/badge.svg?branch=main" alt="CI"></a>
  <img src="https://img.shields.io/badge/Go-1.26+-00ADD8" alt="Go: 1.26+">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue" alt="License: MIT"></a>
  <br>
  <a href="https://github.com/deepseek-ai/deepseek-harness"><img src="https://img.shields.io/badge/Upstream-deepseek--harness-8A2BE2" alt="Upstream: deepseek-harness"></a>
  <a href="https://pi-in-go.dev"><img src="https://img.shields.io/badge/PiG-pi--in--go.dev-25c99b" alt="PiG: pi-in-go.dev"></a>
</p>

---

`pig-dsh` ports [DeepSeek Harness (`dsh`)](https://github.com/deepseek-ai/deepseek-harness) (`dsh-v0.4.1-alpha.1`, commit `c66d0951286d`, MIT) to [PiG](https://github.com/Pi-in-Go/PiG) 1.0.0 as a single Go binary with a terminal frontend, Tern native surface support, and read-only `$DSH_HOME` (`~/.dsh`) drop-in loading.

## Build and run

Requires Go 1.26+ and a matching `pig` binary.

```sh
mkdir -p dist/staged/piglets/pig-dsh/packages
cp -R piglets/pig-dsh/. dist/staged/piglets/pig-dsh/
cp -R components/pig-dsh dist/staged/piglets/pig-dsh/packages/pig-dsh
sed 's|local:\.\./\.\./components/pig-dsh|local:./packages/pig-dsh|g' \
  piglets/pig-dsh/piglet.yaml > dist/staged/piglets/pig-dsh/piglet.yaml

pig piglet validate dist/staged/piglets/pig-dsh/piglet.yaml
pig piglet build dist/staged/piglets/pig-dsh/piglet.yaml --format binary --out ./pig-dsh
./pig-dsh
```

## What is included

| Surface | Details |
| --- | --- |
| Config drop-in | Read-only `$DSH_HOME` (`~/.dsh`) profile and patch loader, including `auxiliary-model` slots and `session-search-sqlite` |
| Presets & permissions | `/preset` (`ptc`, `chat`, `standard`, `minimal`), `/permission` / `Shift+Tab` (`read-only`, `workspace-write`, `danger-full-access`), `auto` per-response review, `/plan` |
| Background jobs | `job_list`, `job_output`, `job_kill`, description-aware jobs with foreground timeout promotion |
| Workspace state | Persisted GoalBar (`/goal`), session feedback (`/feedback`), DSH v4 session takeover (`/sessions`, `/takeover`) |
| Web bridge | Standalone `cmd/pig-dsh-web` (see [`docs/PIGGY-MYGO-INTEGRATION.md`](docs/PIGGY-MYGO-INTEGRATION.md)) |

## Layout

```text
components/pig-dsh/   Go extension (config, presets, jobs, goals, sessions)
piglets/pig-dsh/      Piglet manifest, terminal + Tern frontend, PARITY.md, proof/
cmd/pig-dsh-web/      Standalone web bridge
```

## Test

```sh
go -C components/pig-dsh/extensions/pig-dsh test -count=1 ./...
go -C piglets/pig-dsh/frontend test -count=1 ./...
```

## Upstream and license

Unofficial Go port of [deepseek-ai/deepseek-harness](https://github.com/deepseek-ai/deepseek-harness); not affiliated with or endorsed by DeepSeek. Licensed under [MIT](LICENSE); see [`components/pig-dsh/provenance.json`](components/pig-dsh/provenance.json) and [`piglets/pig-dsh/PARITY.md`](piglets/pig-dsh/PARITY.md).

## Trademark

PiG is an independent project inspired by Pi. Pi is a trademark of Earendil Inc. PiG is not affiliated with, endorsed by, or sponsored by Earendil Inc.
