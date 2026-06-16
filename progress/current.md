# Current Session State
**Date:** 2026-06-16
**Project status:** v0.1 MVP + feat-011 + feat-013 + feat-023 + feat-024 + feat-025 + feat-016 (cross-repo clustering) + feat-019 (SQLite prompt cache).

## What works today

A single `./bin/gitbrag <PATHS...>` command that:
- Accepts a mix of explicit repo paths and parent folders of repos (auto-discovers nested git repos up to `--scan-depth`, default 3).
- Auto-detects your `user.email` per repo (repo-local first, then global `~/.gitconfig`).
- Auto-loads `.env` from cwd so `OPENAI_API_KEY` doesn't need to be exported manually.
- Filters commits by author + optional `--since` / `--until` window.
- Optionally pulls PR titles + descriptions from GitHub via `--enrich-from-github`.
- Builds a STAR-format prompt per repo (previewable with `--dry-run`) and asks an LLM (OpenAI `gpt-4o-mini` by default; `--llm ollama` for fully local) for multiple distinct accomplishment themes.
- **Caches every LLM call** (feat-019) in `~/.gitbrag/cache.db`, keyed by SHA-256(provider+model+prompt+schema). Re-running against the same repo state is near-instant. `--no-cache` skips it, `--clear-cache` wipes it first.
- Sanitizes the LLM response before rendering: drops fabricated SHAs, collapses single-SHA padding, strips stray markdown headers from narrative.
- Filters by significance floor (`--min-significance notable` by default): routine themes hidden unless `--include-routine` is passed.
- **Cross-repo clustering (feat-016):** groups similar themes from different repos by Jaccard title-similarity and re-synthesizes each group into one unified cross-repo narrative via a second LLM call. `--no-cluster` skips it.
- Renders a Markdown report grouped by repo (or cross-repo cluster), each theme carrying title + narrative + key-work bullets + impact + file areas + resume bullet + evidence SHAs + confidence.
- Writes a companion `gitbrag-summary-{timestamp}.md`.
- Output goes to `./gitbrag-report-{timestamp}.md` (+ matching summary file) unless `-o` says otherwise.

## Tests
- **104 tests** across 9 packages, all green: `go test ./... -count=1`.
- `go vet ./...` clean.

## Last smoke run (2026-06-16, post feat-019)

40 repos in `~/Desktop/choplife/micro-service`: cold run ~4 min, second run (100% cache hit) ~8 s, byte-identical report content confirmed by diff. `--no-cache` verified to make zero DB writes; `--clear-cache` verified to wipe then repopulate on the same invocation.

## Commits (this session)
1. `feat(feat-024)` — anti-hallucination prompt floor + output sanitize (2df1a19)
2. `feat(feat-025)` — companion plain-voice summary file + .env auto-load (ec61bef)
3. `docs` — sync features.json + progress for feat-024/025 (33ac38f)
4. `docs` — 2026-06-16 smoke run results (6c0bb96)
5. `feat(feat-016)` — cross-repo clustering (7df2609)
6. `docs` — sync features.json + progress for feat-016 (c17232e)
7. `feat(feat-019)` — SQLite prompt-response cache (0ed0dd3)

## Next steps

1. **Tune clustering threshold / max group size** — the 0.4 Jaccard threshold is a starting point. If loose merges (e.g. nsoft+wallet matched on "transaction") recur, consider raising to 0.5 or capping group size.
2. **`feat-017` (JSON / resume output formats)** — the per-theme shape is now stable across two post-v0.1 features; a `--format json` flag and resume-only renderer are straightforward next.
3. **Cache hygiene** — no TTL or size cap yet on `~/.gitbrag/cache.db`. Fine for now; revisit if it grows unwieldy across many large trees.

## Roadmap items still ahead
- `feat-012` — GitHub user mode (`gitbrag user @handle`)
- `feat-015` — author identity aliases
- `feat-017` — JSON / resume output formats
- `feat-018` — interactive refinement
- `feat-020` — Viper config layering
- `feat-021` — goreleaser release pipeline
- `feat-022` — OSS readiness docs
