# Current Session State
**Date:** 2026-06-17
**Project status:** v0.1 MVP + feat-011 + feat-013 + feat-023 + feat-024 + feat-025 + feat-016 (cross-repo clustering) + feat-019 (SQLite prompt cache) + feat-017 (JSON/resume output) + feat-020 (Viper config layering) + feat-015 (identity aliases).

## What works today

A single `./bin/gitbrag <PATHS...>` command that:
- Accepts a mix of explicit repo paths and parent folders of repos (auto-discovers nested git repos up to `--scan-depth`, default 3).
- **Resolves the full set of "this is me" emails per repo (feat-015):** auto-detected `user.email` (repo-local first, then global `~/.gitconfig`) unioned with every alias saved via `gitbrag identity add/list/remove` (`~/.gitbrag/identity.yaml`). `--author` (repeatable) is a true override — ignores both auto-detect and saved aliases for one-off runs.
- Auto-loads `.env` from cwd so `OPENAI_API_KEY` doesn't need to be exported manually.
- **Resolves every flag through layered config (feat-020):** CLI flag > `GITBRAG_*` env var > `./.gitbrag.yaml` (project) > `~/.gitbrag/config.yaml` (global) > built-in default. `gitbrag config init/get/set` manages the global file.
- Filters commits by author + optional `--since` / `--until` window.
- Optionally pulls PR titles + descriptions from GitHub via `--enrich-from-github`.
- Builds a STAR-format prompt per repo (previewable with `--dry-run`) and asks an LLM (OpenAI `gpt-4o-mini` by default; `--llm ollama` for fully local) for multiple distinct accomplishment themes.
- **Caches every LLM call** (feat-019) in `~/.gitbrag/cache.db`, keyed by SHA-256(provider+model+prompt+schema). `--no-cache` skips it, `--clear-cache` wipes it first.
- Sanitizes the LLM response before rendering: drops fabricated SHAs, collapses single-SHA padding, strips stray markdown headers from narrative.
- Filters by significance floor (`--min-significance notable` by default): routine themes hidden unless `--include-routine` is passed.
- **Cross-repo clustering (feat-016):** groups similar themes from different repos by Jaccard title-similarity and re-synthesizes each group into one unified cross-repo narrative via a second LLM call. `--no-cluster` skips it.
- **Three output formats (feat-017):** `--format markdown` (default), `--format json`, `--format resume` (flat headline-first bullet list). Output extension follows format.
- Writes a companion `gitbrag-summary-{timestamp}.md` (always Markdown).
- Output goes to `./gitbrag-report-{timestamp}.{md|json}` unless `-o` says otherwise.

## Tests
- **168 tests** across 10 packages, all green: `go test ./... -count=1`.
- `go vet ./...` clean.

## Last smoke run (2026-06-17, post feat-015)

`wallet-service`: found a real duplicate identity in the wild — `odebodeopeyemi@gmail.com` (51 commits) vs `odebodeeopeyemi@gmail.com` (3 commits, a typo variant from a misconfigured git client somewhere), silently missing from every prior gitbrag run against this repo. Adding the typo email via `gitbrag identity add` took matched commits from 51 to 54, exactly closing the gap. `--author` override verified to ignore both auto-detect and saved aliases when explicitly passed.

## Commits (recent)
1. `feat(feat-017)` — JSON and resume output formats (032921a)
2. `feat(feat-020)` — Viper config layering + config subcommand (ef0550a)
3. `feat(feat-015)` — author identity aliases (802bfab)

## Session plan (in progress)

User asked to build the remaining product-feature roadmap (parking feat-021/feat-022 distribution work for now — no near-term need to distribute outside this machine). Order:
1. ~~feat-015 — author identity aliases~~ ✅ done
2. **feat-012 — GitHub user mode** (`gitbrag user @handle`) — next
3. feat-018 — interactive refinement

## Roadmap items still ahead
- `feat-012` — GitHub user mode (`gitbrag user @handle`) — **up next**
- `feat-018` — interactive refinement
- `feat-021` — goreleaser release pipeline (parked — no current need to distribute outside this machine)
- `feat-022` — OSS readiness docs (parked alongside feat-021)
