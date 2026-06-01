# gitbrag

Mine your git history for forgotten engineering accomplishments. Point `gitbrag` at one or more local repos and it writes a Markdown report of STAR-format bullets — the stuff you'd otherwise struggle to remember when updating your resume, prepping for an interview, or writing your self-review.

> **Status: v0.1 MVP (pre-release).** The core pipeline works end-to-end against a single repo. See [Roadmap](#roadmap) for what's next.

```
$ ./bin/gitbrag ~/code/my-service
gitbrag dev — analyzing 1 repo(s) with openai/gpt-4o-mini
  - /Users/me/code/my-service  (author: me@company.com, 137 commits) → asking openai ...

Wrote gitbrag-report-20260529-142301.md (1 accomplishment)
```

---

## Table of contents

- [How it works](#how-it-works)
- [Install](#install)
- [Quick start](#quick-start)
- [Try it safely first: `--dry-run`](#try-it-safely-first---dry-run)
- [Choosing an LLM](#choosing-an-llm)
- [All flags](#all-flags)
- [Privacy: what gets sent to the LLM](#privacy-what-gets-sent-to-the-llm)
- [Cost](#cost)
- [What's not in v0.1](#whats-not-in-v01)
- [Roadmap](#roadmap)
- [Development](#development)
- [License](#license)

---

## How it works

For each repo you give it, `gitbrag`:

1. **Finds your commits.** Auto-detects your `user.email` from the repo's `.git/config` (falling back to `~/.gitconfig`) and filters the history to commits you authored.
2. **Extracts metadata.** Commit messages, file paths, line counts, and `Co-authored-by:` trailers. **Never** source code, file contents, or diff bodies.
3. **Builds a STAR-format prompt** with date range, top file-area buckets, and the most impactful commit messages.
4. **Asks an LLM** (OpenAI by default; Ollama opt-in for fully local runs) to write one accomplishment bullet, backed by evidence refs.
5. **Writes a Markdown report** to `./gitbrag-report-{timestamp}.md`.

---

## Install

`gitbrag` is a single Go binary. No runtime dependencies.

### From source (current path)

```bash
git clone https://github.com/odebodeopeyemi/gitbrag.git
cd gitbrag
./init.sh
```

`./init.sh` runs `go mod tidy` and builds `./bin/gitbrag`. Requires **Go 1.22+**.

> Pre-built binaries via Homebrew / `go install` / Docker land in v1.0 (see PRD §6.4).

---

## Quick start

### 1. Set your OpenAI key

Either export it directly:

```bash
export OPENAI_API_KEY=sk-...
```

Or put it in a `.env` file in the project root (already in `.gitignore`):

```bash
# .env
OPENAI_API_KEY=sk-...
```

Then source it before running:

```bash
set -a; . ./.env; set +a
```

> Prefer to keep everything local? Skip this — see [Ollama setup](#option-b-ollama-local-private) below.

### 1b. *(Optional but recommended)* GitHub PR enrichment

If your team writes good PR descriptions but terse commit messages, pulling PR context dramatically improves the bullets. Add a token:

```bash
export GITHUB_TOKEN=ghp_...
```

Then pass `--enrich-from-github`:

```bash
./bin/gitbrag ~/code/my-service --enrich-from-github
```

The token only needs read access. For a fine-grained PAT: select the repos you care about + `Contents: read` and `Pull requests: read`. For a classic PAT: `repo` (private) or `public_repo` (public-only).

The enrichment is auto-skipped for repos that don't have a `github.com` `origin` remote — no error, no flag toggling needed per repo.

### 2. Run against any local clone

```bash
./bin/gitbrag ~/code/my-service
```

You'll get a `gitbrag-report-YYYYMMDD-HHMMSS.md` in the current directory. Open it.

### 3. Try a few options

```bash
# Multiple repos
./bin/gitbrag ~/code/api ~/code/web ~/code/worker

# A whole folder of repos (auto-discovers all nested git repos)
./bin/gitbrag ~/code

# Mix repos and folders
./bin/gitbrag ~/code/my-service ~/work/microservices

# Just the last year
./bin/gitbrag ~/code/my-service --since 2025-01-01

# Custom output path
./bin/gitbrag ~/code/my-service -o accomplishments.md

# Higher-quality model
./bin/gitbrag ~/code/my-service --model gpt-4o
```

### Working on microservices? Point gitbrag at the parent folder.

If your work spans multiple services, keep them under one parent folder (e.g. `~/work/<company>/services/`) and point gitbrag at the folder:

```bash
./bin/gitbrag ~/work/acme/services --since 2025-01-01
```

gitbrag auto-discovers every git repo nested up to 3 levels deep, skipping `node_modules`, `vendor`, `dist`, `build`, and other common noise. **Why it matters:** surveying every service in one run gives the LLM your full footprint across the platform — including the cross-service projects that no single repo's history captures alone (e.g. "shipped the checkout flow" touching `cart-service`, `payment-service`, and `frontend-web`).

Today each service produces its own section. Future versions (v0.3) will detect work spanning multiple services and group them as one project — the parent-folder pattern future-proofs your workflow.

Knobs for folder mode:
- `--scan-depth N` — recurse limit (default 3)
- `--scan-exclude experiments,playground` — skip extra directory names beyond the built-in list

---

## Try it safely first: `--dry-run`

Before any LLM call, see exactly what `gitbrag` would send:

```bash
./bin/gitbrag ~/code/my-service --dry-run
```

This prints the assembled prompt to stdout and exits. No network call, no API key required. Use it to:

- Sanity-check the data before paying for a real run.
- Verify that the privacy boundary holds for *your* repo.
- Hand-tune `--since` / `--until` to scope a window.

---

## Choosing an LLM

### Option A: OpenAI (default)

| | |
|---|---|
| **Default model** | `gpt-4o-mini` |
| **Setup** | Set `OPENAI_API_KEY` (or pass `--openai-key`) |
| **Where data goes** | OpenAI's API — see [Privacy](#privacy-what-gets-sent-to-the-llm) |

Get a key from <https://platform.openai.com/api-keys>. The default `gpt-4o-mini` is cheap; bump to `--model gpt-4o` if you want richer bullets.

### Option B: Ollama (local, private)

| | |
|---|---|
| **Default model** | `llama3` |
| **Setup** | Install Ollama, pull a model, pass `--llm ollama` |
| **Where data goes** | Stays on your machine |

```bash
# 1. Install Ollama: https://ollama.com
# 2. Pull a model
ollama pull llama3

# 3. Make sure the daemon is running
ollama serve  # leave this running in another terminal

# 4. Run gitbrag against it
./bin/gitbrag ~/code/my-service --llm ollama --model llama3
```

> **Note on quality:** small local models (7B class) produce noticeably weaker STAR bullets than `gpt-4o-mini`. If you can't use OpenAI for compliance reasons, that's the right trade-off; otherwise the default is recommended for v0.1.

---

## All flags

| Flag | Default | What it does |
|---|---|---|
| `[PATHS...]` | *(required)* | One or more paths. Each path can be either a git repo or a parent folder containing git repos (auto-discovered up to `--scan-depth`) |
| `--scan-depth N` | `3` | Max directory depth when expanding a folder path into repos |
| `--scan-exclude DIR1,DIR2` | `(built-ins)` | Extra directory names to skip; built-ins: `node_modules`, `vendor`, `dist`, `build`, `target`, `.venv`, `.tox`, `__pycache__` |
| `--since YYYY-MM-DD` | *(none)* | Only commits on or after this date |
| `--until YYYY-MM-DD` | *(none)* | Only commits on or before this date |
| `--author EMAIL` | *(auto from gitconfig)* | Override author email; reserved for v0.2 alias support |
| `--llm {openai,ollama}` | `openai` | Which provider to use |
| `--model NAME` | provider default | Model tag (e.g. `gpt-4o`, `gpt-4o-mini`, `llama3`) |
| `--openai-key KEY` | `$OPENAI_API_KEY` | Inline OpenAI key |
| `--enrich-from-github` | `false` | Pull PR titles + descriptions via the GitHub API. Big quality jump if your team writes good PRs but terse commits |
| `--github-token TOKEN` | `$GITHUB_TOKEN` | GitHub token for the enrichment fetch |
| `-o, --output PATH` | `./gitbrag-report-{timestamp}.md` | Output file |
| `--dry-run` | `false` | Print prompts; skip the LLM call |
| `-v, --verbose` | `false` | Verbose logging |
| `--version` | | Print version and exit |
| `-h, --help` | | Print help and exit |

---

## Privacy: what gets sent to the LLM

**Source code, file contents, and diff bodies never leave your machine.** The privacy boundary is structural — the internal data type that feeds prompt assembly (`model.Contribution`) has no field that could hold such content, and a unit test fails the build if anyone adds one.

| Sent to the LLM | Never sent |
|---|---|
| Commit messages (full body) | Source code |
| File paths | File contents |
| Diff stats (lines +/-) | Diff bodies |
| Repo basenames | Anything in `.gitignore`'d files |
| Date ranges | Secrets, tokens, env vars |

For complete privacy, use `--llm ollama` — then nothing leaves your machine at all.

Want to verify before running? Use `--dry-run` to see the literal prompt.

---

## Cost

With the default `gpt-4o-mini`, a single repo with ~100 commits typically costs **a fraction of a cent** per run. A 10-repo run is still well under a dollar.

`gpt-4o` is roughly 10× more expensive but produces better-grounded bullets. Use it when you're polishing a final resume; stick with `gpt-4o-mini` while iterating.

A response cache (skip re-asking for prompts you've already paid for) lands in v1.0 — see [PRD §6.1](./gitbrag-PRD.md#61-performance).

---

## What's not in v0.1

These are intentionally deferred — see [features.json](./features.json) for the full list and milestones:

- **Scan mode** (`gitbrag scan ~/code`) — v0.2
- **GitHub user mode** (`gitbrag user @handle`) — v0.2
- **GitHub API enrichment** (PR titles/descriptions) — v0.2
- **Author identity aliases** + `~/.gitbrag/identity.yaml` — v0.2
- **Cross-repo clustering** (treat work spanning N repos as one project) — v0.3
- **JSON and resume output formats** — v0.4
- **Interactive refinement** (accept/reject/edit bullets) — v0.4
- **Prompt-response cache** — v1.0
- **Config file** (`~/.gitbrag/config.yaml`) — v1.0
- **Pre-built distribution** (Homebrew, `go install`, Docker) — v1.0

---

## Roadmap

| Version | Scope |
|---|---|
| v0.1 *(current)* | Single repo, local git, OpenAI + Ollama, Markdown output |
| v0.2 | Scan mode, GitHub user mode, API enrichment, author aliases |
| v0.3 | Cross-repo clustering across all 4 signals (PRD §5.4) |
| v0.4 | Interactive refinement; JSON / resume output |
| v1.0 | Caching, config layering, full test coverage, signed releases |

Full design lives in [gitbrag-PRD.md](./gitbrag-PRD.md).

---

## Development

```bash
go test ./...     # run the test suite (currently 56 tests)
go vet ./...      # static checks
go build -o ./bin/gitbrag ./cmd/gitbrag
```

### Project layout

```
cmd/gitbrag/        # thin entrypoint
internal/
  cli/              # Cobra root command + pipeline orchestration
  discovery/        # explicit-path repo discovery (scan / GitHub user → v0.2)
  identity/         # auto-detect user.email from git config
  extraction/       # walk git history via go-git
  llm/              # Provider interface + OpenAI + Ollama + prompt templates
  output/           # Markdown renderer (json / resume → v0.4)
  model/            # Contribution, Cluster, Accomplishment types
```

### Session continuity

This project ships with a small session-journaling layer for AI-assisted work:

- **[CLAUDE.md](./CLAUDE.md)** — architecture summary, build commands, locked decisions.
- **[features.json](./features.json)** — single source of truth for what's built and tested.
- **[progress/](./progress)** — per-session journal so the next session picks up exactly where this one left off.

If you're contributing as a human, you can ignore those files — they exist for the AI workflow but won't interfere with normal Go development.

---

## License

MIT — see PRD §6.4 (LICENSE file lands with the v1.0 polish pass).
