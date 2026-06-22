# gitbrag

Mine your git history for forgotten engineering accomplishments. Point `gitbrag` at one or more local repos — or just give it a GitHub handle — and it writes a Markdown (or JSON, or resume-bullet) report of STAR-format accomplishments: the stuff you'd otherwise struggle to remember when updating your resume, prepping for an interview, or writing your self-review.

```
$ ./bin/gitbrag ~/code/my-service
gitbrag dev — analyzing 1 repo(s) with openai/gpt-4o-mini
  - /Users/me/code/my-service  (author: me@company.com, 137 commits) → asking openai ...
    3 themes extracted

Wrote gitbrag-report-20260621-142301.md (3 accomplishments)
Wrote gitbrag-summary-20260621-142301.md
```

---

## Table of contents

- [How it works](#how-it-works)
- [Install](#install)
- [Quick start](#quick-start)
- [Two ways to run it: paths or a GitHub handle](#two-ways-to-run-it-paths-or-a-github-handle)
- [Make sure gitbrag recognizes all of you](#make-sure-gitbrag-recognizes-all-of-you)
- [Set defaults once with config](#set-defaults-once-with-config)
- [Try it safely first: `--dry-run`](#try-it-safely-first---dry-run)
- [Choosing an LLM](#choosing-an-llm)
- [Output formats](#output-formats)
- [Cross-repo clustering](#cross-repo-clustering)
- [Interactive review](#interactive-review)
- [The prompt cache](#the-prompt-cache)
- [Significance filtering](#significance-filtering)
- [All flags](#all-flags)
- [Privacy: what gets sent to the LLM](#privacy-what-gets-sent-to-the-llm)
- [Cost](#cost)
- [Roadmap](#roadmap)
- [Development](#development)
- [License](#license)

---

## How it works

For each repo gitbrag analyzes, it:

1. **Finds your commits.** Auto-detects `user.email` from the repo's `.git/config` (falling back to `~/.gitconfig`), unions in every alias you've saved (`gitbrag identity add`), and filters history to commits matching any of them.
2. **Extracts metadata.** Commit messages, file paths, line counts, and `Co-authored-by:` trailers. **Never** source code, file contents, or diff bodies. Optionally enriches each commit with its PR title/description via the GitHub API (`--enrich-from-github`).
3. **Builds a STAR-format prompt** per repo, with date range, top file-area buckets, and the most impactful commit messages.
4. **Asks an LLM** (OpenAI by default; Ollama opt-in for fully local runs) for one or more distinct accomplishment themes per repo, scaled to commit volume. Every call is cached, so re-running is near-instant.
5. **Groups similar themes across repos** (e.g. the same pattern rolled out to three payment-provider repos) into one unified cross-repo narrative.
6. **Sanitizes the output** — drops fabricated SHAs, collapses padding, strips stray markdown.
7. *(Optional)* **Walks you through each accomplishment** for accept/reject/edit/regenerate before anything is written (`--interactive`).
8. **Writes a report** — Markdown by default, or JSON / a flat resume-bullet list — plus a short plain-voice summary.

---

## Install

`gitbrag` is a single Go binary. No runtime dependencies.

```bash
git clone https://github.com/odebodeopeyemi/gitbrag.git
cd gitbrag
./init.sh
```

`./init.sh` runs `go mod tidy` and builds `./bin/gitbrag`. Requires **Go 1.26+**.

> Pre-built binaries via Homebrew / `go install` / Docker aren't available yet — see [Roadmap](#roadmap).

---

## Quick start

### 1. Set your OpenAI key

Either export it directly:

```bash
export OPENAI_API_KEY=sk-...
```

Or put it in a `.env` file in the project root (already in `.gitignore`) — **gitbrag auto-loads it**, no `source` needed:

```bash
# .env
OPENAI_API_KEY=sk-...
```

> Prefer to keep everything local? Skip this — see [Ollama setup](#option-b-ollama-local-private) below.

### 2. Run against any local clone

```bash
./bin/gitbrag ~/code/my-service
```

You'll get `gitbrag-report-YYYYMMDD-HHMMSS.md` and a companion `gitbrag-summary-YYYYMMDD-HHMMSS.md` in the current directory.

### 3. Try a few options

```bash
# Multiple repos
./bin/gitbrag ~/code/api ~/code/web ~/code/worker

# A whole folder of repos (auto-discovers all nested git repos)
./bin/gitbrag ~/code

# Just the last year
./bin/gitbrag ~/code/my-service --since 2025-01-01

# Custom output path
./bin/gitbrag ~/code/my-service -o accomplishments.md

# Higher-quality model
./bin/gitbrag ~/code/my-service --model gpt-4o
```

### Working on microservices? Point gitbrag at the parent folder.

```bash
./bin/gitbrag ~/work/acme/services --since 2025-01-01
```

gitbrag auto-discovers every git repo nested up to 3 levels deep, skipping `node_modules`, `vendor`, `dist`, `build`, and other common noise. Surveying every service in one run gives the LLM your full footprint across the platform — and gitbrag will automatically notice and merge the cross-service work (see [Cross-repo clustering](#cross-repo-clustering)).

Knobs for folder mode:
- `--scan-depth N` — recurse limit (default 3)
- `--scan-exclude experiments,playground` — skip extra directory names beyond the built-in list

---

## Two ways to run it: paths or a GitHub handle

### Path mode (above) — analyze repos you've already cloned

```bash
./bin/gitbrag ~/code/my-service ~/code/another-service
```

### User mode — let gitbrag find and clone the repos for you

```bash
export GITHUB_TOKEN=ghp_...   # or put it in .env
./bin/gitbrag user <your-github-handle>
```

This discovers all of `<handle>`'s **public** repos via the GitHub API, clones each to a temp directory, runs the same pipeline, and cleans up the clones afterward. Forks are excluded by default. Identity is resolved automatically from the account's GitHub no-reply commit address + public profile email + any saved aliases — no `--author` needed.

```bash
./bin/gitbrag user octocat --dry-run         # preview without cloning/LLM calls... actually still clones; see below
./bin/gitbrag user octocat --max-repos 5     # cap how many repos to pull
./bin/gitbrag user octocat --include-forks   # include forked repos too
./bin/gitbrag user octocat --token ghp_...   # inline token instead of $GITHUB_TOKEN
```

> Note: `--dry-run` in user mode still discovers and clones repos (so it can show you real prompts) — it just skips the LLM call. v1 scope is public repos only; private repos still need path mode against a clone you already have.

Most of the regular flags work identically in user mode (`--since`, `--format`, `--min-significance`, `--interactive`, etc.) — see [All flags](#all-flags) for which ones are path-mode-only.

---

## Make sure gitbrag recognizes all of you

If you've ever committed under more than one email — a work address, a personal one, or a misconfigured git client — those commits are silently invisible to gitbrag by default. Fix it once, globally:

```bash
gitbrag identity add work@company.com
gitbrag identity add 12345+yourhandle@users.noreply.github.com   # GitHub no-reply, auto-recognized
gitbrag identity list
gitbrag identity remove old@company.com
```

Saved aliases live in `~/.gitbrag/identity.yaml` and are automatically unioned with your auto-detected `user.email` on every future run, across every repo.

If you need a one-off override instead (e.g. inspecting someone else's contributions), `--author email@example.com` (repeatable) replaces auto-detection and aliases entirely for that run only.

---

## Set defaults once with config

Tired of retyping the same flags? Set them once:

```bash
gitbrag config init                       # scaffold ~/.gitbrag/config.yaml with commented defaults
gitbrag config set min-significance headline
gitbrag config set scan-exclude experiments
gitbrag config get llm
```

Precedence: **CLI flag > `GITBRAG_*` env var > `./.gitbrag.yaml`** (project-local, good for team-shared settings) **> `~/.gitbrag/config.yaml`** (your personal global defaults) **> built-in default.** Config keys match flag names exactly (kebab-case).

---

## Try it safely first: `--dry-run`

Before any LLM call, see exactly what `gitbrag` would send:

```bash
./bin/gitbrag ~/code/my-service --dry-run
```

This prints the assembled prompt(s) to stdout and exits. No network call to the LLM provider, no API key required (path mode). Use it to:

- Sanity-check the data before paying for a real run.
- Verify the privacy boundary holds for *your* repo.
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

> If `ollama serve` prints `address already in use`, the daemon is already running (e.g. started automatically on login) — skip that step and go straight to step 4.

> **Note on quality:** small local models (7B class) produce noticeably weaker STAR bullets than `gpt-4o-mini`. If you can't use OpenAI for compliance reasons, that's the right trade-off; otherwise the default is recommended.

You can set your preferred default permanently: `gitbrag config set llm ollama`.

---

## Output formats

```bash
./bin/gitbrag ~/code/my-service --format markdown   # default — detailed per-repo report
./bin/gitbrag ~/code/my-service --format json        # structured data for downstream tooling
./bin/gitbrag ~/code/my-service --format resume       # flat, headline-first bullet list — paste straight into a resume
```

The output filename extension follows the format (`.md` for markdown/resume, `.json` for json). The companion summary file is always Markdown regardless of `--format`.

---

## Cross-repo clustering

When the same pattern shows up across multiple repos — the same payment-provider reporting wired into three services, the same gRPC migration done in two — gitbrag detects the similarity (by title overlap) and merges them into a single cross-repo narrative instead of repeating the same bullet N times. The report shows a `## Cross-repo` section listing the repos it spans.

```bash
./bin/gitbrag ~/work/services --no-cluster   # disable — keep one section per repo
```

---

## Interactive review

Review every accomplishment before it's written:

```bash
./bin/gitbrag ~/code/my-service --interactive   # or -i
```

For each one you'll see the title and resume bullet, then choose:

| Key | Action |
|---|---|
| `Enter` | Accept as-is |
| `r` | Reject — drop it from the final report |
| `e` | Edit the title and/or resume bullet inline |
| `f` | Give free-text feedback and have the LLM regenerate it — your feedback is treated as ground truth |
| `s` | Skip remaining — accept everything left unreviewed |

---

## The prompt cache

Every LLM call (per-repo synthesis, cross-repo merge, summary, interactive regenerate) is cached at `~/.gitbrag/cache.db`, keyed by the exact provider + model + prompt + schema. Re-running against unchanged history is near-instant and free.

```bash
./bin/gitbrag ~/code/my-service --no-cache       # skip the cache for this run
./bin/gitbrag ~/code/my-service --clear-cache    # wipe it first, then run
```

---

## Significance filtering

Not every commit is brag-worthy. Each theme is tagged `headline` / `notable` / `routine`, and routine work (scaffolding, one-line fixes, repeated plumbing) is hidden by default so your report stays signal-dense.

```bash
./bin/gitbrag ~/code/my-service --include-routine            # show everything
./bin/gitbrag ~/code/my-service --min-significance headline   # only the headline-worthy stuff
```

---

## All flags

### Shared (path mode and `gitbrag user`)

| Flag | Default | What it does |
|---|---|---|
| `--since YYYY-MM-DD` | *(none)* | Only commits on or after this date |
| `--until YYYY-MM-DD` | *(none)* | Only commits on or before this date |
| `--llm {openai,ollama}` | `openai` | Which provider to use |
| `--model NAME` | provider default | Model tag (e.g. `gpt-4o`, `gpt-4o-mini`, `llama3`) |
| `--openai-key KEY` | `$OPENAI_API_KEY` | Inline OpenAI key |
| `--enrich-from-github` | `false` | Pull PR titles + descriptions via the GitHub API |
| `--github-token TOKEN` | `$GITHUB_TOKEN` | Token for `--enrich-from-github` |
| `-o, --output PATH` | `./gitbrag-report-{timestamp}.{md,json}` | Output file |
| `--format {markdown,json,resume}` | `markdown` | Output shape — see [Output formats](#output-formats) |
| `--min-significance {headline,notable,routine}` | `notable` | Lowest tier to include |
| `--include-routine` | `false` | Shortcut for `--min-significance routine` |
| `--no-cluster` | `false` | Skip cross-repo clustering |
| `--no-cache` | `false` | Skip the prompt-response cache |
| `--clear-cache` | `false` | Wipe the cache before running |
| `-i, --interactive` | `false` | Review each accomplishment before writing — see [Interactive review](#interactive-review) |
| `--dry-run` | `false` | Print prompts; skip the LLM call |
| `-v, --verbose` | `false` | Verbose logging |
| `--version` | | Print version and exit |
| `-h, --help` | | Print help and exit |

### Path mode only

| Flag | Default | What it does |
|---|---|---|
| `[PATHS...]` | *(required)* | One or more paths — each a git repo or a parent folder of repos |
| `--scan-depth N` | `3` | Max directory depth when expanding a folder path into repos |
| `--scan-exclude DIR1,DIR2` | `(built-ins)` | Extra directory names to skip; built-ins: `node_modules`, `vendor`, `dist`, `build`, `target`, `.venv`, `.tox`, `__pycache__` |
| `--author EMAIL` | *(auto + saved aliases)* | Repeatable. True override — ignores auto-detection and saved aliases for this run |

### `gitbrag user <handle>` only

| Flag | Default | What it does |
|---|---|---|
| `--token TOKEN` | `$GITHUB_TOKEN` | GitHub token (required) |
| `--include-forks` | `false` | Include forked repositories |
| `--max-repos N` | `0` (no cap) | Cap on repos to discover/clone |

### Subcommands

| Command | What it does |
|---|---|
| `gitbrag identity add\|list\|remove <email>` | Manage saved email aliases — see [above](#make-sure-gitbrag-recognizes-all-of-you) |
| `gitbrag config init\|get\|set` | Manage `~/.gitbrag/config.yaml` — see [above](#set-defaults-once-with-config) |
| `gitbrag user <handle>` | GitHub user mode — see [above](#two-ways-to-run-it-paths-or-a-github-handle) |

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
| PR titles/descriptions *(only with `--enrich-from-github`)* | |

For complete privacy, use `--llm ollama` — then nothing leaves your machine at all.

Want to verify before running? Use `--dry-run` to see the literal prompt.

---

## Cost

With the default `gpt-4o-mini`, a single repo with ~100 commits typically costs **a fraction of a cent** per run. A 10-repo run is still well under a dollar.

Re-runs are effectively free — every prompt is cached (see [The prompt cache](#the-prompt-cache)), so iterating on flags like `--format` or `--min-significance` against the same history doesn't re-call the LLM.

`gpt-4o` is roughly 10× more expensive than `gpt-4o-mini` but produces better-grounded bullets. Use it when you're polishing a final resume; stick with the default while iterating.

---

## Roadmap

The core product roadmap is complete. What's left is purely distribution — not needed unless you want to share gitbrag with someone who isn't building from source:

- **Pre-built distribution** (Homebrew tap, `go install`, signed releases, Docker image)
- **OSS readiness docs** (LICENSE file, CONTRIBUTING.md, issue templates)

Full design history lives in [gitbrag-PRD.md](./gitbrag-PRD.md); current build/test status per feature lives in [features.json](./features.json).

---

## Development

```bash
go test ./...     # run the test suite (209 tests across 10 packages)
go vet ./...      # static checks
go build -o ./bin/gitbrag ./cmd/gitbrag
```

### Project layout

```
cmd/gitbrag/        # thin entrypoint
internal/
  cli/              # Cobra command tree (root, user, config, identity) + pipeline orchestration
  cache/            # SQLite prompt-response cache
  clustering/       # cross-repo theme grouping (Jaccard title similarity)
  config/           # Viper-backed layered config
  discovery/        # explicit-path / folder-scan / GitHub-user repo discovery
  identity/         # email auto-detection + saved alias resolution
  extraction/       # walk git history via go-git; GitHub PR enrichment
  llm/              # Provider interface + OpenAI + Ollama + prompt templates
  output/           # Markdown / JSON / resume renderers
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

MIT — LICENSE file lands alongside the OSS-readiness pass (see [Roadmap](#roadmap)).
