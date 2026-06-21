# Current Session State
**Date:** 2026-06-21
**Project status:** v0.1 MVP + feat-011 + feat-013 + feat-023 + feat-024 + feat-025 + feat-016 + feat-019 + feat-017 + feat-020 + feat-015 + feat-012 (GitHub user mode).

## What works today

A single `./bin/gitbrag <PATHS...>` command, plus a new `gitbrag user <handle>` mode:
- Path mode: mixes explicit repo paths and parent folders of repos (auto-discovers nested git repos up to `--scan-depth`).
- **User mode (feat-012):** `gitbrag user <handle>` discovers a GitHub user's public repos via the API, clones them to a temp dir, and runs the same pipeline. Forks excluded by default; identity resolved from the GitHub no-reply address + public profile email + saved aliases. `--token`/`--include-forks`/`--max-repos`.
- **Identity (feat-015):** auto-detected `user.email` unioned with saved aliases (`gitbrag identity add/list/remove`, `~/.gitbrag/identity.yaml`). `--author` is a true override.
- **Layered config (feat-020):** CLI flag > `GITBRAG_*` env > `./.gitbrag.yaml` > `~/.gitbrag/config.yaml` > default. `gitbrag config init/get/set`.
- **Prompt cache (feat-019):** `~/.gitbrag/cache.db`, `--no-cache`/`--clear-cache`.
- **Cross-repo clustering (feat-016):** groups similar themes across repos into one narrative. `--no-cluster`.
- **Three output formats (feat-017):** `--format markdown|json|resume`.
- Anti-hallucination sanitize pass + significance-floor filtering (`--min-significance`, `--include-routine`).
- Companion `gitbrag-summary-{timestamp}.md` plain-voice file.

## Tests
- **188 tests** across 10 packages, all green: `go test ./... -count=1`. `go vet` clean.

## Commits (recent)
1. `feat(feat-020)` — Viper config layering + config subcommand (ef0550a)
2. `feat(feat-015)` — author identity aliases (802bfab)
3. `feat(feat-012)` — GitHub user mode (27031d4)

## Session plan (in progress)

Building the remaining product-feature roadmap (feat-021/feat-022 distribution work parked — no near-term need to distribute outside this machine).
1. ~~feat-015 — author identity aliases~~ ✅
2. ~~feat-012 — GitHub user mode~~ ✅
3. **feat-018 — interactive refinement** — next

## Roadmap items still ahead
- `feat-018` — interactive refinement (accept/reject/edit bullets, regenerate with feedback) — **up next**
- `feat-021` — goreleaser release pipeline (parked)
- `feat-022` — OSS readiness docs (parked alongside feat-021)
