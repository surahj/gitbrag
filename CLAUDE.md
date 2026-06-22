# gitbrag

A local-first Go CLI that mines git history to surface forgotten engineering accomplishments as STAR-format bullets. Read `docs/PRD.md` for full product context; read `README.md` for user-facing usage.

## Status

Feature-complete for the product roadmap. Two run modes (local paths, `gitbrag user <handle>`), identity aliases, layered config, three output formats, cross-repo clustering, interactive review, a prompt cache, and significance filtering are all shipped and tested. Only distribution work remains (goreleaser release pipeline, OSS readiness docs) — not started, and not needed until there's an actual reason to share the binary with someone who won't build from source.

## How to build and run

```bash
./init.sh                  # bootstrap: tidy modules, build binary to ./bin/gitbrag
./bin/gitbrag <paths...>   # run against local repo path(s) or a folder of repos
./bin/gitbrag user <handle> # or analyze a GitHub user's public repos instead
go test ./...               # run all tests (200+ across 10 packages)
go vet ./...                # static checks
```

## Architecture

Standard Go layout: `cmd/gitbrag/main.go` is a thin entrypoint; everything real lives under `internal/`.

```
cmd/gitbrag/           # binary entrypoint
internal/
  cli/                 # Cobra command tree (root, user, config, identity) + pipeline orchestration
  cache/                # SQLite prompt-response cache, keyed by provider+model+prompt+schema
  clustering/           # cross-repo theme grouping (Jaccard title similarity, union-find)
  config/                # Viper-backed layered config (flag > env > project file > global file > default)
  discovery/            # repo discovery: explicit paths / folder scan / GitHub user mode
  identity/              # email resolution: git-config auto-detect + saved aliases + GitHub identity
  extraction/            # git.go (go-git) commit walking + github.go (go-github) PR enrichment
  llm/                   # Provider interface (OpenAI + Ollama) + prompt templates + postprocess/sanitize
  output/                 # Markdown / JSON / resume renderers
  model/                  # Contribution, Cluster, Accomplishment types — privacy boundary lives here
```

Flow: discovery → identity resolution → extraction → (LLM synthesis per repo) → cross-repo clustering → (optional interactive review) → output.

## Locked decisions (from PRD, as actually implemented)

- **Language:** Go 1.26+ — single-binary distribution.
- **CLI:** Cobra + Viper.
- **Git:** `go-git/go-git` (pure-Go, no CGo) — used for both local extraction and cloning in `gitbrag user` mode.
- **GitHub:** `google/go-github`.
- **LLM providers:** OpenAI (default, `gpt-4o-mini`) and Ollama (opt-in via `--llm ollama`). This inverts PRD §5.5.2 by user direction — do not "fix" the default back to Ollama.
- **SQLite:** `modernc.org/sqlite` (pure-Go, no CGo) for the prompt cache.
- **Distribution:** `goreleaser` planned (Homebrew tap, GitHub Releases, Docker image) — not yet started, parked.
- **Privacy invariant:** source code, file contents, and diffs are NEVER sent to LLMs. Only metadata (commit messages, PR titles/descriptions, file paths, stats). Structurally enforced — `model.Contribution` has no field that could hold such content, and a unit test fails the build if one is ever added.

## What's shipped

- **Path mode** (`gitbrag <paths...>`) and **GitHub user mode** (`gitbrag user <handle>`, public repos only, v1 scope) feed the same pipeline.
- **Identity:** auto-detected `user.email` unioned with saved aliases (`gitbrag identity add/list/remove`, `~/.gitbrag/identity.yaml`). `--author` is a true one-off override.
- **Config layering:** `gitbrag config init/get/set`, precedence CLI flag > `GITBRAG_*` env > `./.gitbrag.yaml` > `~/.gitbrag/config.yaml` > built-in default.
- **Multi-bullet detailed report per repo:** narrative + key work + impact + file areas + resume bullet + evidence SHAs, per theme, scaled to commit volume.
- **GitHub PR enrichment** (`--enrich-from-github`) pulls PR titles/descriptions into the prompt.
- **Anti-hallucination sanitize pass:** drops fabricated SHAs, collapses padding, strips stray markdown headers.
- **Significance filtering:** `headline`/`notable`/`routine` tiers; routine hidden by default (`--include-routine` / `--min-significance` to change).
- **Cross-repo clustering:** groups similar themes across repos (Jaccard title similarity) into one unified narrative via a second LLM call. `--no-cluster` to disable.
- **Three output formats:** `--format markdown|json|resume`.
- **Interactive review** (`--interactive`/`-i`): accept/reject/edit/regenerate-with-feedback per accomplishment before the report is written.
- **Prompt-response cache:** `~/.gitbrag/cache.db`, keyed by provider+model+prompt+schema. `--no-cache`/`--clear-cache`.
- **Companion summary file:** a short plain-voice overview alongside the detailed report.

## What's not started

- `goreleaser` release pipeline (cross-platform binaries, Homebrew tap, Docker image).
- OSS readiness docs (LICENSE file, CONTRIBUTING.md, issue templates).

Neither is blocking anything — they only matter once there's a real need to distribute the binary to someone who won't `go build` it themselves.

## Working conventions

- Clean-state rule: commit working state before risky changes; never leave the tree broken without a `WIP:` commit explaining what's unfinished.
- One feature at a time. Don't bundle a refactor with a feature add.
- Don't claim a feature is tested until the test actually passes — no speculative claims.
- Privacy: when touching the LLM layer, double-check the prompt assembly path. The "Sent to LLM" vs "Never sent" table in `README.md` (mirroring PRD §5.5.4) is the contract.
- Commit messages: short subject + 2-4 short paragraphs covering what/why. Don't enumerate every test added or write a verification essay in the commit body — that detail belongs in the PR description or chat response, not git history.
- No `Co-Authored-By` trailer in commits.
