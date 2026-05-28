# Product Requirements Document: gitbrag

| | |
|---|---|
| **Project** | gitbrag — engineering accomplishment miner |
| **Version** | 0.1 (Draft) |
| **Status** | Draft for review |
| **Last updated** | May 14, 2026 |
| **License** | MIT (open source) |

---

## 1. Overview

### 1.1 Problem statement

Engineers lose track of their most impactful work across jobs. By the time they're updating a resume or preparing for an interview, the migration they led two roles ago, the perf fix that saved the company real money, the service they bootstrapped from scratch — it's all fuzzy.

The result: candidates underperform in interviews not because they lack accomplishments, but because they can't articulate the ones they have.

Existing tools don't address this:

- GitHub profiles show *activity* (green squares), not *accomplishments*.
- Resume builders assume the user already remembers what they did.
- LinkedIn auto-suggestions are generic and shallow.
- Personal note-taking requires discipline most engineers don't maintain.

### 1.2 Vision

A local-first CLI tool that engineers point at their git history (local clones plus optional GitHub enrichment) and get back interview-ready accomplishment statements. The work the engineer forgot they did, surfaced in a format that lands the next job.

### 1.3 Core hypothesis

> If we mine an engineer's commits, PRs, and code review history across multiple repos, we can stitch together coherent accomplishment narratives that the engineer themselves would have forgotten — and that meaningfully strengthen their interview, resume, and performance-review positioning.

### 1.4 Solution summary

`gitbrag` is an open-source CLI that:

1. Discovers git repos via three input modes (explicit paths, folder scan, GitHub user).
2. Identifies the user's contributions via author identity resolution.
3. Extracts metadata from local git plus the GitHub API.
4. Clusters related work across repos into coherent project narratives.
5. Generates STAR-format accomplishment bullets via Ollama (local) or OpenAI (hosted).
6. Outputs a Markdown report grouped by time period and project.

---

## 2. Goals and non-goals

### 2.1 Goals

- Surface forgotten high-impact work from an engineer's git history.
- Support work that spans multiple repos (microservices reality).
- Preserve user privacy — source code and diffs never leave the machine.
- Be trivially installable and runnable (single `pip install`, single command).
- Build a foundation friendly to open source contributions.

### 2.2 Non-goals

- v0.1 will not crawl Jira, Linear, Notion, Slack, or any non-git source.
- v0.1 will not ship a web UI or hosted service.
- The tool will not auto-publish anything to LinkedIn, GitHub profile READMEs, or elsewhere.
- The tool will not score, rank, or compare engineers.
- The tool will not attempt to detect lies or verify claims beyond linking to evidence.
- v0.1 will not support non-git VCS (Mercurial, SVN, Perforce).
- v0.1 will not support GitLab or Bitbucket APIs (but architecture must make this addable).

---

## 3. Target users

### 3.1 Primary persona — senior engineer job hunting

**Aisha, 32, senior backend engineer, 8 years across 4 companies.**

- Updating her resume after 3 years at current role.
- Remembers vague themes ("did a lot of payments work") but not specifics.
- Has an upcoming interview that asks for STAR examples.
- Has both public GitHub and GitHub Enterprise repos cloned locally.

### 3.2 Secondary persona — personal-brand builder

**Marcus, 27, full-stack engineer, 4 years experience.**

- Wants a stronger GitHub profile README and LinkedIn presence.
- Side projects scattered across 20+ repos.
- Has open source contributions he's forgotten about.

### 3.3 Tertiary persona — performance-review prep

**Lin, 35, staff engineer at a large tech company.**

- Writing her self-review for a promotion packet.
- Did important cross-service work she needs to articulate.
- Most of her work is in GitHub Enterprise behind SSO.

---

## 4. User stories

- As an engineer prepping for an interview, I want to run one command and get a list of impactful things I've done, so I can pick the strongest ones to talk about.
- As an engineer with work spanning microservices, I want the tool to recognize that a feature spanned 5 repos and describe it as one coherent project, not 5 fragments.
- As a privacy-conscious user, I want the option to run everything locally so neither my code nor my metadata leaves my machine.
- As a resume updater, I want output in a clean format I can paste into my resume or LinkedIn.
- As an open source contributor, I want a clean codebase with tests and documentation so I can submit improvements.

---

## 5. Functional requirements

### 5.1 Input modes

The tool MUST support three ways for users to specify which repos to analyze.

**5.1.1 Explicit paths**

```bash
gitbrag /path/to/repo1 /path/to/repo2 [flags]
```

**5.1.2 Folder scan**

```bash
gitbrag scan ~/code [--depth 3] [flags]
```

Recursively finds `.git` directories. Default depth = 3. Skips `node_modules`, `vendor`, and other dependency directories.

**5.1.3 GitHub user**

```bash
gitbrag user @username --token $GITHUB_TOKEN [--include-forks]
```

Queries the GitHub API for repos the user has contributed to:

- Repos owned by the user.
- Repos where the user has merged PRs.
- Optionally: repos where the user has open issues or PRs (`--include-open`).
- Forks excluded by default; opt-in via `--include-forks`.

### 5.2 Author identity resolution

The tool MUST correctly identify which commits belong to the user.

**5.2.1 Auto-detection**

- Read `~/.gitconfig` for default `user.email`.
- Read each repo's local config for repo-specific overrides.

**5.2.2 Manual aliases**

```bash
gitbrag ... --author old@company.com --author personal@gmail.com
```

**5.2.3 GitHub no-reply emails**

- Recognize `12345+username@users.noreply.github.com` patterns.
- Resolve via GitHub API when a token is provided.

**5.2.4 Identity config file**

Optional `~/.gitbrag/identity.yaml`:

```yaml
emails:
  - me@company-a.com
  - me@company-b.com
  - personal@gmail.com
github_usernames:
  - myhandle
```

`gitbrag identity add` / `gitbrag identity list` manage this file.

### 5.3 Data extraction

**5.3.1 Local git extraction**

For each repo, extract commits authored by the user:

- SHA, author date, committer date.
- Commit message (full body).
- Files changed (paths only — never contents).
- Lines added / removed (stats only).
- Branch name when available from reflog.
- Co-authors parsed from `Co-authored-by:` trailers.

**5.3.2 GitHub API extraction** (when `--enrich-from-github` or in `user` mode)

For each repo with a GitHub remote:

- PRs authored by the user: title, description (body), linked issues, merge status, review status.
- PR review comments authored by the user (signal of cross-team impact).
- Issues authored or closed by the user.
- Repo metadata: description, primary language, stars, fork status, topics.

### 5.4 Cross-repo clustering

The tool MUST attempt to identify work that spans multiple repos and present it as a single project.

Clustering signals, in priority order:

1. **Shared ticket references** — commits or PRs mentioning the same external ID (`JIRA-123`, `LIN-456`, `closes #789`, `[PROJ-42]`).
2. **Branch name correlation** — the same branch name (e.g. `feat/checkout-v2`) appearing across multiple repos around the same time.
3. **Cross-mention** — PR descriptions in one repo that name another repo or service.
4. **Temporal correlation** — bursts of activity on related repos within a tight time window, weighted by repo similarity (shared topics, shared contributors, naming patterns like `*-service` / `*-frontend`).

Each cluster receives a generated name, start/end date, and a list of contributing repos. Singleton clusters (single-repo work) are valid output too.

### 5.5 LLM synthesis

**5.5.1 Provider strategy**

v0.1 ships with two providers behind a single `LLMProvider` interface:

- **Ollama** (default) — runs locally; nothing leaves the user's machine.
- **OpenAI** (opt-in) — higher output quality; requires sending metadata to OpenAI's API.

```bash
gitbrag ... --llm ollama --model llama3
gitbrag ... --llm openai --model gpt-4o --openai-key $OPENAI_API_KEY
```

> **Note:** Anthropic Claude is explicitly out of scope for v0.1 by project owner preference. The provider abstraction makes it addable as a future contribution if desired.

**5.5.2 Provider selection logic**

1. If `--llm` flag is provided, use it.
2. Else if `OPENAI_API_KEY` is set in env, prompt user (one-time, persisted to config) to choose default.
3. Else default to Ollama; fail with a clear setup message if Ollama isn't running.

**5.5.3 Prompt strategy**

For each cluster, the LLM receives:

- Cluster name and date range.
- Repo names, descriptions, and primary languages.
- Up to N PR titles + descriptions (truncated to fit model context).
- Up to N commit message samples (prioritizing larger / longer-description commits).
- File path patterns touched (e.g. "`payments/*`, `auth/*`").
- Diff stats (additive only — no diffs themselves).

It returns a structured response:

```json
{
  "title": "Led migration of checkout flow to microservices",
  "star_bullet": "Led migration of checkout flow from monolithic Rails app to three Go microservices (cart, payment, frontend), coordinating with 2 teams over 6 months. Reduced p99 checkout latency from 1.8s to 320ms and eliminated weekly deploys-related outages.",
  "confidence": 0.82,
  "evidence_refs": ["cart-service#234", "payment-service#891", "frontend-web#445"]
}
```

**5.5.4 Data sent to LLM — explicit boundaries**

| Sent to LLM | Never sent to LLM |
|---|---|
| Commit messages | Source code |
| PR titles and descriptions | File contents |
| Issue titles and bodies | Diffs |
| File paths | Secrets, tokens, env vars |
| Diff stats (lines +/-) | Anything from `.gitignore`'d files |
| Repo names and descriptions | |

A `--dry-run` flag previews exactly what would be sent before sending.

### 5.6 Output

**5.6.1 Default — Markdown report**

Written to `./gitbrag-report-{timestamp}.md`. Structure:

```markdown
# Engineering accomplishments — Jane Doe
*Generated 2026-05-14, covering 2020-01-01 to 2026-05-14*

## ACME Corp (2022–2025)

### Checkout migration (Q3 2023 – Q1 2024)
**Spanned repos:** cart-service, payment-service, frontend-web

Led migration of checkout flow from monolithic Rails app to three Go microservices,
coordinating with 2 teams over 6 months. Reduced p99 checkout latency from 1.8s to
320ms and eliminated weekly outages tied to monolith deploys.

**Evidence:** 47 commits, 12 PRs
([cart-service#234](...), [payment-service#891](...), [frontend-web#445](...))

### Database performance overhaul (Q2 2023)
...
```

**5.6.2 Optional formats**

- `--format json` — for tool integration.
- `--format stdout` — for piping into other tools.
- `--format resume` — minimal one-liner per accomplishment, suitable for direct paste.

**5.6.3 Interactive refinement** (post-v0.1)

- Review each generated bullet, accept / reject / edit.
- Regenerate a specific bullet with user-provided feedback.

### 5.7 Configuration

Precedence (highest first):

1. CLI flags.
2. Environment variables (`GITBRAG_*`, `OPENAI_API_KEY`, `GITHUB_TOKEN`).
3. `./.gitbrag.yaml` (project-local).
4. `~/.gitbrag/config.yaml` (user-global).
5. Built-in defaults.

`gitbrag config init` scaffolds a default config file.

---

## 6. Non-functional requirements

### 6.1 Performance

- Single-repo analysis (~1000 user commits): under 30 seconds, excluding LLM time.
- 10-repo scan: under 3 minutes, excluding LLM time.
- LLM responses cached in SQLite at `~/.gitbrag/cache.db`, keyed by prompt hash.

### 6.2 Privacy and security

- **Source code, file contents, and diffs are NEVER sent to LLM providers.** Only metadata.
- GitHub tokens read from env or prompted; never written to plaintext config.
- Default LLM provider is local Ollama; OpenAI is explicit opt-in.
- README contains a "What data goes where" section with a clear table.
- Tool is offline-capable when using Ollama (only requires network for GitHub enrichment).

### 6.3 Reliability

- Graceful degradation when GitHub API is rate-limited (continue with local-only).
- Clear error and setup instructions when Ollama isn't running.
- Per-repo failures don't kill the whole run.
- All long-running operations are resumable from cache.

### 6.4 Open source readiness

- MIT license.
- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, issue templates, PR templates.
- Test coverage target: 80% on core extraction and clustering logic.
- `golangci-lint` and `go vet` in CI; PRs blocked on lint failures.
- All exported identifiers documented per Go conventions (`go doc` clean).
- Cross-platform: macOS, Linux, Windows — native binaries for each via `goreleaser`.
- Multiple install paths, all single-command:
  - `brew install gitbrag` (Homebrew tap, published by `goreleaser`)
  - `go install github.com/<owner>/gitbrag/cmd/gitbrag@latest`
  - `curl -sSL https://.../install.sh | sh` (downloads matching binary from GitHub Releases)
  - `docker run ghcr.io/<owner>/gitbrag` (for CI / restricted environments)
- No runtime dependencies on the user's machine — single static binary.

---

## 7. Technical architecture

### 7.1 Stack

| Concern | Choice | Notes |
|---|---|---|
| Language | Go 1.22+ | Single-binary distribution, strong CLI ecosystem |
| CLI framework | Cobra + Viper | De facto standard (kubectl, gh, hugo) |
| Local git | `go-git/go-git` | Pure-Go, no libgit2 dep |
| GitHub API | `google/go-github` | Active, well-typed |
| Ollama | `ollama/ollama/api` | Official Go client |
| OpenAI | `sashabaranov/go-openai` | De facto community SDK |
| Output | `text/template` + `lipgloss` | Stdlib templates + terminal styling |
| Cache | `modernc.org/sqlite` | Pure-Go SQLite, no CGo |
| Config | Viper (YAML) | Pairs with Cobra |
| Logging | `log/slog` (stdlib) | Structured, no external dep |
| Testing | `testing` + `testify` | Stdlib + assertions |
| Linting | `golangci-lint` | Bundles ~50 linters |
| Distribution | `goreleaser` | Cross-platform binaries, Homebrew tap, Docker image, all from one config |

### 7.2 Module layout

Standard Go project layout — `cmd/` for binaries, `internal/` for private packages, `pkg/` reserved for anything we'd let other tools import (probably nothing in v0.1).

```
gitbrag/
  cmd/
    gitbrag/
      main.go             # Thin entrypoint, hands off to internal/cli
  internal/
    cli/
      root.go             # Cobra root command
      analyze.go          # `gitbrag <paths...>` and `gitbrag scan`
      user.go             # `gitbrag user @handle`
      config.go           # `gitbrag config ...`
      identity.go         # `gitbrag identity ...`
    discovery/
      paths.go            # Explicit-path mode
      scan.go             # Recursive folder scan
      github_user.go      # GitHub user mode
    identity/
      resolver.go         # Email + username matching
      store.go            # ~/.gitbrag/identity.yaml
    extraction/
      git.go              # go-git based
      github.go           # go-github based
    clustering/
      signals.go          # Ticket refs, branch names, mentions, time
      grouper.go          # Apply signals, build clusters
    llm/
      provider.go         # LLMProvider interface
      ollama.go
      openai.go
      prompts.go          # STAR-format prompt templates (embedded via //go:embed)
    output/
      markdown.go
      json.go
      resume.go
    config/
      config.go           # Viper-backed
    cache/
      sqlite.go           # Prompt-response cache
    model/
      types.go            # Contribution, Cluster, Accomplishment
  testdata/
    fixtures/             # Sample repo bundles for tests
  docs/
  .goreleaser.yaml
  Dockerfile
  Makefile
  go.mod
  go.sum
```

### 7.3 Data model

```go
type Contribution struct {
    Repo            string
    SHA             string
    AuthorEmail     string
    Date            time.Time
    Message         string
    FilesChanged    []string
    LinesAdded      int
    LinesRemoved    int
    Branch          string
    PRNumber        *int
    PRTitle         string
    PRDescription   string
    LinkedIssues    []string
    ReviewComments  []string // comments user left on others' PRs
}

type Cluster struct {
    Name          string
    StartDate     time.Time
    EndDate       time.Time
    Repos         []string
    Contributions []Contribution
    SignalsUsed   []string // which clustering signals grouped these
}

type Accomplishment struct {
    Cluster      Cluster
    Title        string
    StarBullet   string
    Confidence   float64
    EvidenceRefs []string
}
```

### 7.4 LLM provider interface

```go
type Provider interface {
    Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error)
    Name() string
    Model() string
}

type CompletionRequest struct {
    Prompt     string
    JSONSchema []byte // optional; when set, provider requests structured output
}

type CompletionResponse struct {
    Text         string
    TokensUsed   int
    FinishReason string
}
```

Both `OllamaProvider` and `OpenAIProvider` satisfy this interface. Future providers (Claude, Gemini, llama.cpp via HTTP) only need to implement the same three methods. The `context.Context` is non-negotiable — every LLM call must be cancellable, both for `Ctrl+C` and for per-call timeouts.

---

## 8. CLI design summary

```
gitbrag [PATHS...] [OPTIONS]        # Analyze explicit repo paths
gitbrag scan <DIR> [OPTIONS]        # Recursively find and analyze
gitbrag user <@USERNAME> [OPTIONS]  # Analyze via GitHub API
gitbrag config [get|set|init]
gitbrag identity [add|list|remove]
gitbrag cache [clear|stats]
```

Common flags:

| Flag | Purpose |
|---|---|
| `--since YYYY-MM-DD` / `--until YYYY-MM-DD` | Time window |
| `--author EMAIL` (repeatable) | Identity aliases |
| `--llm {ollama,openai}` | Choose provider |
| `--model NAME` | Specific model |
| `--enrich-from-github` | Add GitHub API to local clones |
| `--token TOKEN` | GitHub token (or use `$GITHUB_TOKEN`) |
| `--format {markdown,json,stdout,resume}` | Output format |
| `--output FILE` | Output path |
| `--no-cache` / `--clear-cache` | Cache control |
| `--dry-run` | Show what would be sent to LLM, don't call it |
| `-v` / `--verbose` | Verbose logging |

---

## 9. MVP scope — v0.1

Aggressive cut to validate the core thesis quickly:

**In:**

- `gitbrag <PATHS...>` — explicit paths only.
- Local git extraction only (no GitHub API).
- No clustering — one section per repo.
- Ollama only (with clear install instructions on failure).
- Markdown output only.
- Author email auto-detected from `~/.gitconfig`.

**Out (until v0.2+):**

- Scan mode, GitHub user mode.
- GitHub API enrichment.
- OpenAI provider.
- Cross-repo clustering.
- JSON / resume output formats.
- Interactive refinement.

**Goal of v0.1:** Validate the core thesis — does an LLM, given an engineer's commit history, generate output that surprises them with forgotten work?

- If yes → v0.2 layers on GitHub enrichment and OpenAI.
- If no → rework prompts and few-shot examples before scaling.

---

## 10. Roadmap

| Version | Scope | Estimated effort |
|---|---|---|
| v0.1 | Validation: single-repo, local git, Ollama, Markdown | ~2 weeks |
| v0.2 | GitHub API enrichment, scan mode, OpenAI provider, author aliases | ~2 weeks |
| v0.3 | Cross-repo clustering (all 4 signals) | ~3 weeks |
| v0.4 | Interactive refinement, JSON/resume formats | ~2 weeks |
| v1.0 | Polish: caching, perf, full test coverage, docs site | ~2 weeks |
| Future | GitLab, Bitbucket, GitHub Enterprise SSO, Jira/Linear enrichment, VSCode extension | — |

---

## 11. Success metrics

**v0.1 validation:**

- Run against author's own GitHub: does output surface ≥3 forgotten accomplishments? (Binary self-assessment.)
- Run against 5 friendly users' git history: ≥3 of 5 report "this is what I'd actually say in an interview."

**Post-v1.0 adoption:**

- GitHub stars (vanity but directional).
- pip installs per week.
- Active issues and PRs from external contributors.
- Citations in blog posts and resume guides.

**Quality:**

- User-reported "this is interview-ready" rate per generated bullet.
- Hallucination rate — claims not supported by linked evidence.
- Cluster precision — % of multi-repo clusters that users confirm are actually one project.

---

## 12. Risks and mitigations

### 12.1 Technical risks

| Risk | Severity | Mitigation |
|---|---|---|
| Local LLMs (Ollama 7B class) produce weak STAR bullets | High | Bench against OpenAI in v0.1; invest in prompt engineering and few-shot examples; document tradeoff openly |
| GitHub API rate limits in `user` mode | Medium | Aggressive caching, exponential backoff, partial-result mode |
| Clustering false positives (unrelated work merged) | Medium | Always show evidence; let users split clusters in interactive mode |
| `go-git` performance on huge repos | Low | Stream commits via iterators, paginate, cache parsed history. Fallback: shell out to `git` binary for the slowest operations |

### 12.2 Validation risks

| Risk | Severity | Mitigation |
|---|---|---|
| Most impactful engineering work is in private/Enterprise repos | High | Local-first design sidesteps this — tool works on any local clone regardless of remote |
| Output sounds plausible but generic ("implemented features, fixed bugs") | High | Heavy prompt iteration in v0.1; require concrete numbers / file paths / time ranges in output schema |
| Users distrust LLM-generated claims about their own work | Medium | Show evidence with every bullet; confidence score; never auto-publish |

### 12.3 Privacy risks

| Risk | Severity | Mitigation |
|---|---|---|
| Users accidentally send sensitive PR descriptions to OpenAI | High | Default to Ollama; `--dry-run` preview; README warning section |
| GitHub tokens leaked via logs or configs | High | Never log tokens; never write to config files; recommend fine-grained short-lived tokens |
| Cache stores sensitive metadata on disk indefinitely | Medium | `--clear-cache`; document cache contents in README; encrypted cache as future option |

---

## 13. Open questions

- Should v0.1 support multiple repo paths even without clustering? **Lean: yes** — analyzes each separately and presents as separate sections.
- Should the tool generate a narrative (paragraph) version in addition to bullets? **Lean: defer to v0.4.**
- Right granularity for clusters — quarter, half-year, project lifecycle? **Lean: let the LLM infer breaks from activity gaps.**
- Should we ship a "demo mode" that runs against a sample public repo with mocked LLM output? **Lean: yes**, for docs and contributor onboarding.
- Should `gitbrag user` mode work without a token (using only public, unauthenticated endpoints)? **Lean: yes for v0.2**, with a warning about rate limits.

---

## 14. Out of scope (explicit)

The following are intentionally excluded to keep scope tight:

- Hiring, recruiter, or sourcing use cases.
- Resume scoring or "improvement" suggestions.
- Job matching or recommendation.
- Sentiment analysis of code reviews ("how nice were you in PRs").
- Skill detection or technology tagging.
- Auto-publishing to LinkedIn, GitHub profile README, or any external surface.
- Comparing the user against other engineers.
- Generating cover letters, recommendation letters, or other long-form writing.

---

## 15. Glossary

| Term | Definition |
|---|---|
| **STAR** | Situation, Task, Action, Result — a common interview-answer format |
| **Cluster** | A group of contributions across one or more repos that constitute a single "project" |
| **Contribution** | An individual commit, PR, or review by the user |
| **Provider** | An LLM backend (Ollama or OpenAI in v0.1) |
| **Enrichment** | Augmenting local git data with GitHub API data (PR descriptions, reviews) |

---

*This is a living document. Once the project repo exists, this PRD lives at `docs/PRD.md` and accepts PRs.*
