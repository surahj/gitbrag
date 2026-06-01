# Current Session State
**Date:** 2026-06-01
**Project status:** v0.1 MVP shipped + three post-v0.1 refinements landed.

## What works today

A single `./bin/gitbrag <PATHS...>` command that:
- Accepts a mix of explicit repo paths and **parent folders of repos** (auto-discovers nested git repos up to `--scan-depth`, default 3). Smoke: 39 microservices found in one folder pass.
- Auto-detects your `user.email` per repo (repo-local first, then global `~/.gitconfig`).
- Filters commits by author + optional `--since` / `--until` window.
- Optionally pulls **PR titles + descriptions** from GitHub via `--enrich-from-github` for richer prompt context.
- Builds a STAR-format prompt per repo (previewable with `--dry-run`) and asks an LLM (OpenAI `gpt-4o-mini` by default; `--llm ollama` for fully local) for **multiple distinct accomplishment themes**, not one collapsed bullet.
- Renders a Markdown report grouped by repo, each theme carrying title + multi-paragraph narrative + key-work bullets + impact + file areas + resume bullet + evidence SHAs + confidence.
- Output goes to `./gitbrag-report-{timestamp}.md` unless `-o` says otherwise.

## Tests
- **76 tests** across 7 packages, all green: `go test ./... -count=1`.
- `go vet ./...` clean.

## Memory pinned for future sessions
- **OpenAI is the default LLM** (Ollama is opt-in via `--llm ollama`). This inverts PRD §5.5.2 per user direction. Don't "fix" the default back.
- **Test-before-commit:** for milestone or multi-file commits, run the full uncached suite + `go vet` + a binary smoke and **ask** before reaching for `git commit`.

## Currently open question
**How to make the report more accurate for work repos where commit messages are terse.** Three families discussed but not built:
- **A — Structural digest** — extract function signatures, test names, type names from diffs locally; no source leak (~3hr)
- **B — Per-file diff stats + path richness** — no source leak, lowest effort (~30min)
- **C — Two-stage local-cloud hybrid** — local Ollama summarizes diffs, only summaries to OpenAI; no source leak (~3-4hr)
- **`--include-diffs`** — full source goes to OpenAI; only appropriate for personal projects, NOT employer code

User leaning toward C for work-repo accuracy. Decision pending after a real-world run on the full microservice tree.

## Recent commits
```
af2a684 feat(feat-011): smart-path discovery — repo or folder, auto-detected
5a5f714 feat(feat-013): GitHub PR enrichment via --enrich-from-github
b024cdb feat(feat-023): detailed multi-bullet report per repo
c8f6b6c feat(feat-010): close v0.1 MVP — strict-mode schema fix + live OpenAI smoke + progress sync
c9a08a8 docs: add README with quick start, flag reference, privacy + cost notes
7011ba8 chore: ignore .env files so secrets never get committed
e465982 feat(feat-009): Markdown renderer + end-to-end pipeline wiring
```

## To pick up from here

1. **Read the full-folder run.** User ran gitbrag against the choplife microservice tree (39 services); `gitbrag-report-20260601-104303.md` is on disk (gitignored). Look at it. Decide what's missing.
2. **Pick a diff-handling path based on observed gaps:**
   - If the bullets are good enough → ship Family B for the small accuracy bump, call it done.
   - If terse-commit services produced weak bullets → build Family C (the elegant answer for work repos).
   - If user gives explicit OK for source-to-OpenAI on personal projects → also build `--include-diffs` as an opt-in.
3. **After diff strategy lands:** the next high-leverage PRD step is `feat-016` (cross-repo clustering). The smart-paths refactor we just shipped is the right input for it — when 39 services are surveyed together, clustering can finally detect work that spans multiple repos.

## Other roadmap items still ahead
- `feat-012` — GitHub user mode (`gitbrag user @handle`)
- `feat-015` — author identity aliases (`~/.gitbrag/identity.yaml`)
- `feat-017` — JSON / resume output formats
- `feat-018` — interactive refinement
- `feat-019` — SQLite prompt cache
- `feat-020` — Viper config layering
- `feat-021` — goreleaser release pipeline
- `feat-022` — OSS readiness docs (LICENSE, CONTRIBUTING.md, GH templates)
- The user separately asked for a `gitbrag summarize` subcommand that compresses a detailed report into resume-ready bullets. Not yet built; deferred until the detail side is stable.
