# Current Session State
**Date:** 2026-06-17
**Project status:** v0.1 MVP + feat-011 + feat-013 + feat-023 + feat-024 + feat-025 + feat-016 (cross-repo clustering) + feat-019 (SQLite prompt cache) + feat-017 (JSON/resume output) + feat-020 (Viper config layering).

## What works today

A single `./bin/gitbrag <PATHS...>` command that:
- Accepts a mix of explicit repo paths and parent folders of repos (auto-discovers nested git repos up to `--scan-depth`, default 3).
- Auto-detects your `user.email` per repo (repo-local first, then global `~/.gitconfig`).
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
- **141 tests** across 10 packages, all green: `go test ./... -count=1`.
- `go vet ./...` clean.

## Last smoke run (2026-06-17, post feat-020)

`wallet-service` (51 commits, 4 themes), isolated `$HOME` to avoid touching the real global config: set `min-significance: headline` via `gitbrag config set` only (no flag) — run kept exactly 1 theme (the only headline-tier one, "Mass Crediting System") and hid the other 3 as routine, matching known significance data exactly. Then ran with explicit `--min-significance notable` — flag correctly overrode the config value, all 4 themes returned. Confirms config layering drives real filtering behavior end-to-end, not just validation.

## Commits (recent)
1. `feat(feat-016)` — cross-repo clustering (7df2609)
2. `feat(feat-019)` — SQLite prompt-response cache (0ed0dd3)
3. `feat(feat-017)` — JSON and resume output formats (032921a)
4. `feat(feat-020)` — Viper config layering + config subcommand (ef0550a)

## Next steps

Open candidates, no strong lean yet — ask the user which direction:
1. **`feat-021`** — goreleaser release pipeline (cross-platform binaries, Homebrew tap, Docker image). Needed before anyone besides the author can install it.
2. **`feat-012`/`feat-015`/`feat-018`** — product features (GitHub user mode, identity aliases, interactive refinement).
3. **`feat-022`** — OSS readiness docs (LICENSE, CONTRIBUTING, README privacy table). Pairs naturally with feat-021 if going public.
4. **Clustering threshold tuning** — minor, only worth doing if loose merges (like nsoft+wallet matching on "transaction") recur in practice.

## Roadmap items still ahead
- `feat-012` — GitHub user mode (`gitbrag user @handle`)
- `feat-015` — author identity aliases
- `feat-018` — interactive refinement
- `feat-021` — goreleaser release pipeline
- `feat-022` — OSS readiness docs
