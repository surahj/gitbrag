# gitbrag

A local-first Go CLI that mines git history to surface forgotten engineering accomplishments as STAR-format bullets. Read `gitbrag-PRD.md` for full product context.

## Status

Pre-code. PRD exists at `gitbrag-PRD.md`. v0.1 MVP scope is defined in `features.json`.

## How to build and run

```bash
./init.sh              # bootstrap: tidy modules, build binary to ./bin/gitbrag
./bin/gitbrag <path>   # run against a repo path (MVP usage)
go test ./...          # run all tests
go vet ./...           # static checks
golangci-lint run      # lint (once configured)
```

## Architecture (target — per PRD §7)

Standard Go layout: `cmd/gitbrag/main.go` is a thin entrypoint; everything real lives under `internal/`.

```
cmd/gitbrag/           # binary entrypoint
internal/
  cli/                 # Cobra commands (root, analyze, scan, user, config, identity)
  discovery/           # find repos: explicit paths / scan / GitHub user mode
  identity/            # resolve which commits belong to the user
  extraction/          # git.go (go-git) and github.go (go-github)
  clustering/          # cross-repo project detection (ticket refs, branches, mentions, time)
  llm/                 # Provider interface + Ollama and OpenAI impls + prompt templates
  output/              # markdown / json / resume renderers
  config/              # Viper-backed config
  cache/               # SQLite prompt-response cache
  model/               # Contribution, Cluster, Accomplishment types
```

Flow: discovery → identity resolution → extraction → clustering → LLM synthesis → output.

## Locked decisions (from PRD)

- **Language:** Go 1.22+ — single-binary distribution.
- **CLI:** Cobra + Viper.
- **Git:** `go-git/go-git` (pure-Go, no CGo).
- **GitHub:** `google/go-github`.
- **LLM providers (v0.1):** OpenAI (default) and Ollama (opt-in via `--llm ollama` for privacy-conscious users). NOTE: this inverts PRD §5.5.2 by user direction. Claude is explicitly out of scope for v0.1.
- **SQLite:** `modernc.org/sqlite` (pure-Go, no CGo) for the prompt cache.
- **Distribution:** `goreleaser` — Homebrew tap, GitHub Releases, Docker image, all from one config.
- **Privacy invariant:** source code, file contents, and diffs are NEVER sent to LLMs. Only metadata (commit messages, PR titles/descriptions, file paths, stats).

## v0.1 MVP cut (PRD §9)

In: `gitbrag <PATHS...>` only; local git only; OpenAI (default) + Ollama (opt-in); Markdown output only; one section per repo (no clustering); author email from `~/.gitconfig`.

Out until later: scan mode, GitHub user mode, GitHub API enrichment, clustering, json/resume formats, interactive refinement.

## Where things live

- **Feature tracking:** `features.json` — single source of truth for what's built and tested. Update `implemented`/`tested` only after work actually passes.
- **Session journal:** `progress/current.md` (latest state) + `progress/sessions/YYYY-MM-DD.md` (per-day log). Read `progress/current.md` first when starting a new session.
- **Bootstrap command:** `./init.sh`.

## Working conventions

- Clean-state rule: commit working state before risky changes; never leave the tree broken without a `WIP:` commit explaining what's unfinished.
- One feature at a time. Don't bundle a refactor with a feature add.
- Don't mark a feature `tested: true` until the test actually passes — no speculative ticks.
- Privacy: when touching the LLM layer, double-check the prompt assembly path. The "Sent to LLM" vs "Never sent" table in PRD §5.5.4 is the contract.
