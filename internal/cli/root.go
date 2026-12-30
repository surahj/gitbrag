// Package cli wires up the Cobra command tree for the gitbrag binary: the
// root path-based invocation (`gitbrag [PATHS...]`) plus the user, config,
// and identity subcommands.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/cache"
	"github.com/odebodeopeyemi/gitbrag/internal/clustering"
	"github.com/odebodeopeyemi/gitbrag/internal/config"
	"github.com/odebodeopeyemi/gitbrag/internal/discovery"
	"github.com/odebodeopeyemi/gitbrag/internal/extraction"
	"github.com/odebodeopeyemi/gitbrag/internal/identity"
	"github.com/odebodeopeyemi/gitbrag/internal/llm"
	"github.com/odebodeopeyemi/gitbrag/internal/model"
	"github.com/odebodeopeyemi/gitbrag/internal/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

const dateLayout = "2006-01-02"

// renderer is satisfied by output.MarkdownReport, output.JSONReport, and
// output.ResumeReport — whichever --format selects.
type renderer interface {
	Render(w io.Writer) error
}

// Options is the parsed, validated form of every shared flag on the root
// command. Downstream packages (extraction, llm, output) consume this struct
// rather than reading flag state directly.
type Options struct {
	Paths   []string // positional args — repo paths to analyze (v0.1 requires ≥1)
	Since   string   // YYYY-MM-DD; empty = no lower bound
	Until   string   // YYYY-MM-DD; empty = no upper bound
	Authors []string // override identities; empty = auto-detect from ~/.gitconfig
	LLM       string // "openai" (default) or "ollama" — inverts PRD §5.5.2 per user direction
	Model     string // provider-specific model name; empty = provider default
	OpenAIKey         string // overrides OPENAI_API_KEY env var
	EnrichFromGitHub  bool   // pull PR titles + descriptions via GitHub API
	GitHubToken       string // overrides GITHUB_TOKEN env var
	ScanDepth         int    // max depth when expanding a folder path into nested repos; 0 = default 3
	ScanExclude       []string // additional dir names to skip when scanning folders
	Output            string // output file path; empty = auto-name gitbrag-report-{timestamp}.md
	Format            string // output format: markdown (default) | json | resume
	MinSignificance   string // floor tier to include: headline|notable|routine (default notable)
	IncludeRoutine    bool   // sugar: include routine themes too (sets effective floor to routine)
	NoCluster         bool   // skip cross-repo clustering pass
	NoCache           bool   // skip the prompt-response cache for this run
	ClearCache        bool   // wipe the cache before running
	GitHubIdentityEmails []string // set internally by `gitbrag user` mode; when non-empty, takes precedence over Authors and is immune to config-layering (see defaultRun)
	Interactive bool   // review each accomplishment (accept/reject/edit/regenerate) before writing the report
	DryRun  bool     // build prompts and print them; never call the LLM (PRD §5.5.4 preview)
	Verbose bool
}

// Version is set by main from the linker-injected version string so that
// Cobra's built-in --version flag has something to print.
var Version = "dev"

// bindPipelineFlags registers every flag shared between the path-based root
// command and `gitbrag user` (feat-012), binding each to opts so both
// entrypoints feed defaultRun identically via config.Load(cmd.Flags()).
//
// Deliberately NOT included here: --author, --scan-depth, --scan-exclude.
// Those are root-only: scan-depth/scan-exclude only make sense when
// resolving local folder-of-repos paths (gitbrag user already hands
// defaultRun concrete single-repo clone paths), and --author is replaced in
// user mode by GitHub-derived identity (see Options.GitHubIdentityEmails) —
// registering it here would let config-layering's blanket re-read in
// applyConfig silently clobber that resolved identity back to empty.
func bindPipelineFlags(f *pflag.FlagSet, opts *Options) {
	f.StringVar(&opts.Since, "since", "", "only include commits on or after this date (YYYY-MM-DD)")
	f.StringVar(&opts.Until, "until", "", "only include commits on or before this date (YYYY-MM-DD)")
	f.StringVar(&opts.LLM, "llm", "openai", "LLM provider: openai (default) or ollama (local, privacy-conscious)")
	f.StringVar(&opts.Model, "model", "", "provider-specific model name (e.g. gpt-4o, gpt-4o-mini, llama3)")
	f.StringVar(&opts.OpenAIKey, "openai-key", "", "OpenAI API key (overrides $OPENAI_API_KEY)")
	f.BoolVar(&opts.EnrichFromGitHub, "enrich-from-github", false, "pull PR titles + descriptions via the GitHub API (recommended for teams that write good PRs but terse commits)")
	f.StringVar(&opts.GitHubToken, "github-token", "", "GitHub token for --enrich-from-github (overrides $GITHUB_TOKEN)")
	f.StringVarP(&opts.Output, "output", "o", "", "output file path (default: gitbrag-report-{timestamp}.md)")
	f.StringVar(&opts.Format, "format", "markdown", "output format: markdown | json | resume")
	f.StringVar(&opts.MinSignificance, "min-significance", "notable", "lowest tier to include: headline | notable | routine")
	f.BoolVar(&opts.IncludeRoutine, "include-routine", false, "include routine themes (scaffolding, one-line fixes, repeated plumbing); same as --min-significance routine")
	f.BoolVar(&opts.NoCluster, "no-cluster", false, "skip cross-repo clustering pass (keep one section per repo)")
	f.BoolVar(&opts.NoCache, "no-cache", false, "skip the prompt-response cache; always call the LLM")
	f.BoolVar(&opts.ClearCache, "clear-cache", false, "wipe the prompt-response cache before running")
	f.BoolVar(&opts.DryRun, "dry-run", false, "build LLM prompts and print them to stdout; never call the LLM")
	f.BoolVarP(&opts.Verbose, "verbose", "v", false, "verbose logging")
	f.BoolVarP(&opts.Interactive, "interactive", "i", false, "review each accomplishment (accept/reject/edit/regenerate with feedback) before writing the report")
}

// NewRootCmd builds the root Cobra command. runFn is the pipeline entrypoint
// invoked once flags have been parsed into Options; tests pass a stub.
func NewRootCmd(runFn func(*cobra.Command, *Options) error) *cobra.Command {
	opts := &Options{}

	cmd := &cobra.Command{
		Use:   "gitbrag [PATHS...]",
		Short: "Mine git history for forgotten engineering accomplishments",
		Long: `gitbrag analyzes commits you authored across one or more local git repositories
(or a GitHub user's public repos via the "user" subcommand) and generates
STAR-format accomplishment bullets via an LLM (OpenAI by default, or --llm
ollama for a local model that keeps metadata on your machine).

Pass one or more repo paths, or run "gitbrag user <handle>" instead.
See README.md for full usage and docs/PRD.md for the original design.`,
		Version:       Version,
		Args:          cobra.MinimumNArgs(1),
		SilenceUsage:  true, // pipeline errors aren't usage errors
		SilenceErrors: true, // main prints errors itself
		RunE: func(c *cobra.Command, args []string) error {
			opts.Paths = args
			if runFn == nil {
				return fmt.Errorf("pipeline not wired yet (feat-003 onward)")
			}
			return runFn(c, opts)
		},
	}

	f := cmd.Flags()
	f.StringSliceVar(&opts.Authors, "author", nil, "author email override; repeatable")
	f.IntVar(&opts.ScanDepth, "scan-depth", 0, "max directory depth when a path is a folder of repos (default 3)")
	f.StringSliceVar(&opts.ScanExclude, "scan-exclude", nil, "additional directory names to skip when scanning folders; repeatable")
	bindPipelineFlags(f, opts)

	cmd.AddCommand(newConfigCmd())
	cmd.AddCommand(newIdentityCmd())
	cmd.AddCommand(newUserCmd(opts, runFn))

	return cmd
}

// Execute parses os.Args and runs the root command. main calls this.
// It installs a SIGINT handler so Ctrl+C cancels any in-flight context-aware
// work (extraction walks, LLM calls).
func Execute(stderr io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	cmd := NewRootCmd(defaultRun)
	cmd.SetErr(stderr)
	if err := cmd.ExecuteContext(ctx); err != nil {
		fmt.Fprintln(stderr, "gitbrag:", err)
		return 1
	}
	return 0
}

// applyConfig overwrites every Options field with v's resolved value. v
// already encodes the full precedence chain (flag > env > project config >
// global config > flag default) for each key, since v was built via
// config.Load(cmd.Flags()) — so this is a flat re-read, not a merge.
func applyConfig(v *viper.Viper, opts *Options) {
	opts.Since = v.GetString("since")
	opts.Until = v.GetString("until")
	opts.Authors = v.GetStringSlice("author")
	opts.LLM = v.GetString("llm")
	opts.Model = v.GetString("model")
	opts.OpenAIKey = v.GetString("openai-key")
	opts.EnrichFromGitHub = v.GetBool("enrich-from-github")
	opts.GitHubToken = v.GetString("github-token")
	opts.ScanDepth = v.GetInt("scan-depth")
	opts.ScanExclude = v.GetStringSlice("scan-exclude")
	opts.Output = v.GetString("output")
	opts.Format = v.GetString("format")
	opts.MinSignificance = v.GetString("min-significance")
	opts.IncludeRoutine = v.GetBool("include-routine")
	opts.NoCluster = v.GetBool("no-cluster")
	opts.NoCache = v.GetBool("no-cache")
	opts.ClearCache = v.GetBool("clear-cache")
	opts.DryRun = v.GetBool("dry-run")
	opts.Verbose = v.GetBool("verbose")
}

// defaultRun is the production pipeline entrypoint. Currently chains
// discovery → identity → extraction. LLM synthesis (feat-006/007) and the
// Markdown renderer (feat-009) land next.
func defaultRun(cmd *cobra.Command, opts *Options) error {
	out := cmd.OutOrStdout()
	ctx := cmd.Context()

	// Auto-load .env from the current working directory so users don't need
	// to remember `set -a; source .env; set +a` before every run. Shell-set
	// env vars always win over file values.
	if n, err := loadDotEnvFile(".env"); err != nil {
		return err
	} else if n > 0 && opts.Verbose {
		fmt.Fprintf(out, "loaded %d var(s) from .env\n", n)
	}

	// Resolve config layering: CLI flags > env (GITBRAG_*) > ./.gitbrag.yaml
	// > ~/.gitbrag/config.yaml > each flag's built-in default. Any flag the
	// user did NOT pass on this invocation is overwritten here with the
	// layered value; flags the user did pass are untouched (viper checks
	// pflag.Changed internally).
	if v, err := config.Load(cmd.Flags()); err != nil {
		// A malformed config file silently ignored would be more confusing
		// than an explicit warning — the user's settings just wouldn't take
		// effect with no indication why. Not fatal: the run still proceeds
		// on flags/defaults alone.
		fmt.Fprintf(out, "warning: config load failed (%v) — using flags/defaults only\n", err)
	} else {
		applyConfig(v, opts)
	}

	format := opts.Format
	if format == "" {
		format = "markdown"
	}
	switch format {
	case "markdown", "json", "resume":
	default:
		return fmt.Errorf("--format: expected one of markdown, json, resume, got %q", format)
	}

	since, err := parseDate("--since", opts.Since)
	if err != nil {
		return err
	}
	until, err := parseDate("--until", opts.Until)
	if err != nil {
		return err
	}
	if opts.Until != "" {
		// Extract takes an inclusive instant; --until includes the entire UTC date.
		until = until.AddDate(0, 0, 1).Add(-time.Nanosecond)
	}

	// Resolve the significance floor for the report. The default hides
	// routine work (scaffolding, one-line fixes, repeated plumbing); the
	// engineer reveals it with --include-routine or --min-significance.
	floor := opts.MinSignificance
	if floor == "" {
		floor = llm.SigNotable
	}
	if !llm.ValidSignificanceFloor(floor) {
		return fmt.Errorf("--min-significance: expected one of headline, notable, routine, got %q", floor)
	}
	if opts.IncludeRoutine {
		floor = llm.SigRoutine
	}

	repos, err := discovery.FromPaths(opts.Paths, discovery.Options{
		MaxDepth: opts.ScanDepth,
		Excludes: opts.ScanExclude,
	})
	if err != nil {
		return err
	}

	var provider llm.Provider
	if !opts.DryRun {
		provider, err = llm.New(llm.FactoryOptions{
			Provider:  opts.LLM,
			Model:     opts.Model,
			OpenAIKey: opts.OpenAIKey,
		})
		if err != nil {
			return err
		}
		// Wrap with the prompt-response cache unless the user opted out.
		if !opts.NoCache {
			if c, err := cache.Open(cache.DefaultPath()); err != nil {
				if opts.Verbose {
					fmt.Fprintf(out, "  (cache unavailable: %v)\n", err)
				}
			} else {
				if opts.ClearCache {
					if cerr := c.Clear(); cerr != nil && opts.Verbose {
						fmt.Fprintf(out, "  (cache clear failed: %v)\n", cerr)
					}
				}
				// c is closed when the command returns via the deferred close below.
				defer c.Close()
				provider = llm.NewCachingProvider(provider, c)
			}
		}
		fmt.Fprintf(out, "gitbrag %s — analyzing %d repo(s) with %s/%s\n", Version, len(repos), provider.Name(), provider.Model())
	} else {
		fmt.Fprintf(out, "gitbrag %s — DRY RUN: previewing prompts for %d repo(s); LLM will NOT be called\n\n", Version, len(repos))
	}

	// gitbrag user mode resolves identity from the GitHub handle (no-reply
	// address + profile email + saved aliases) and sets this instead of
	// Authors — it must win over both --author and config-layered Authors.
	authorOverrides := opts.Authors
	if len(opts.GitHubIdentityEmails) > 0 {
		authorOverrides = opts.GitHubIdentityEmails
	}

	var accs []model.Accomplishment
	var hiddenThemes int
	var hiddenRepos []string
	for _, r := range repos {
		emails, err := identity.ResolveEmails(r, authorOverrides)
		if err != nil {
			return err
		}
		emailLabel := strings.Join(emails, ", ")
		contribs, err := extraction.Extract(ctx, extraction.Options{
			RepoPath: r,
			Emails:   emails,
			Since:    since,
			Until:    until,
		})
		if err != nil {
			return err
		}

		if opts.EnrichFromGitHub {
			token := opts.GitHubToken
			if token == "" {
				token = os.Getenv("GITHUB_TOKEN")
			}
			if token == "" {
				return fmt.Errorf("--enrich-from-github needs a GitHub token: set GITHUB_TOKEN or pass --github-token")
			}
			before := time.Now()
			contribs, err = extraction.EnrichWithGitHub(ctx, r, token, contribs, "")
			if err != nil {
				return fmt.Errorf("enrich %s with GitHub: %w", r, err)
			}
			n := 0
			for _, c := range contribs {
				if c.PRNumber != nil {
					n++
				}
			}
			fmt.Fprintf(out, "    enriched %d/%d commits with PR data (%s)\n", n, len(contribs), time.Since(before).Round(time.Second))
		}

		if opts.DryRun {
			if len(contribs) == 0 {
				fmt.Fprintf(out, "--- %s (author: %s): 0 commits — no prompt to build ---\n\n", r, emailLabel)
				continue
			}
			prompt, err := llm.BuildRepoPrompt(r, contribs)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "--- %s (author: %s, %d commits) ---\n", r, emailLabel, len(contribs))
			fmt.Fprintln(out, prompt)
			continue
		}

		if len(contribs) == 0 {
			fmt.Fprintf(out, "  - %s  (author: %s): 0 commits — skipping\n", r, emailLabel)
			continue
		}
		prompt, err := llm.BuildRepoPrompt(r, contribs)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "  - %s  (author: %s, %d commits) → asking %s ...\n", r, emailLabel, len(contribs), provider.Name())
		resp, err := provider.Complete(ctx, llm.CompletionRequest{
			Prompt:     prompt,
			JSONSchema: llm.AccomplishmentsSchema(),
		})
		if err != nil {
			return err
		}
		bullets, err := llm.DecodeAccomplishments(resp.Text)
		if err != nil {
			return fmt.Errorf("decode response for %s: %w", r, err)
		}
		bullets = llm.Sanitize(bullets, contribs)
		if len(bullets) == 0 {
			fmt.Fprintf(out, "    (LLM returned no themes for %s)\n", r)
			continue
		}
		kept, hidden := llm.FilterBySignificance(bullets, floor)
		hiddenThemes += hidden
		if len(kept) == 0 {
			// Every theme in this repo was below the floor — the repo drops
			// out of the report entirely (e.g. a payment-provider repo of
			// pure reporting plumbing). Track it so the notice can name it.
			hiddenRepos = append(hiddenRepos, filepath.Base(r))
			fmt.Fprintf(out, "    %d theme%s — all routine, hidden\n", hidden, plural(hidden))
			continue
		}
		cluster := model.Cluster{
			Name:          r,
			Repos:         []string{r},
			StartDate:     firstDate(contribs),
			EndDate:       lastDate(contribs),
			Contributions: contribs,
		}
		for _, b := range kept {
			accs = append(accs, model.Accomplishment{
				Cluster:      cluster,
				Title:        b.Title,
				Narrative:    b.Narrative,
				KeyWork:      b.KeyWork,
				Impact:       b.Impact,
				FileAreas:    b.FileAreas,
				ResumeBullet: b.ResumeBullet,
				EvidenceRefs: b.EvidenceRefs,
				Confidence:   b.Confidence,
				Significance: b.Significance,
			})
		}
		if hidden > 0 {
			fmt.Fprintf(out, "    %d theme%s kept, %d hidden as routine\n", len(kept), plural(len(kept)), hidden)
		} else {
			fmt.Fprintf(out, "    %d theme%s extracted\n", len(kept), plural(len(kept)))
		}
	}

	if opts.DryRun {
		return nil
	}
	if len(accs) == 0 {
		if hiddenThemes > 0 {
			fmt.Fprintf(out, "All %d theme%s were routine and hidden. Re-run with --include-routine to see them.\n",
				hiddenThemes, plural(hiddenThemes))
		} else {
			fmt.Fprintln(out, "No accomplishments generated (no matching commits in any repo).")
		}
		return nil
	}

	// Cross-repo clustering: group similar themes from different repos and
	// re-synthesize each group into one unified accomplishment.
	if len(accs) > 1 && !opts.NoCluster {
		accs = runClusteringPass(ctx, out, provider, accs)
	}

	if opts.Interactive {
		regenerate := func(a model.Accomplishment, feedback string) (model.Accomplishment, error) {
			return refineAccomplishment(ctx, provider, a, feedback)
		}
		var rerr error
		accs, rerr = reviewInteractively(cmd.InOrStdin(), out, accs, regenerate)
		if rerr != nil {
			return rerr
		}
		if len(accs) == 0 {
			fmt.Fprintln(out, "All accomplishments were rejected during review. Nothing to write.")
			return nil
		}
	}

	timestamp := time.Now()
	ext := ".md"
	if format == "json" {
		ext = ".json"
	}
	reportPath := opts.Output
	if reportPath == "" {
		reportPath = fmt.Sprintf("gitbrag-report-%s%s", timestamp.Format("20060102-150405"), ext)
	}
	f, err := os.Create(reportPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", reportPath, err)
	}
	defer f.Close()

	var report renderer
	switch format {
	case "json":
		report = output.JSONReport{GeneratedAt: timestamp, Accomplishments: accs, HiddenThemes: hiddenThemes, HiddenRepos: hiddenRepos}
	case "resume":
		report = output.ResumeReport{GeneratedAt: timestamp, Accomplishments: accs}
	default:
		report = output.MarkdownReport{GeneratedAt: timestamp, Accomplishments: accs, HiddenThemes: hiddenThemes, HiddenRepos: hiddenRepos}
	}
	if err := report.Render(f); err != nil {
		return fmt.Errorf("render report: %w", err)
	}
	fmt.Fprintf(out, "\nWrote %s (%d accomplishment%s)\n", reportPath, len(accs), plural(len(accs)))

	if hiddenThemes > 0 {
		notice := fmt.Sprintf("Hidden as routine: %d theme%s", hiddenThemes, plural(hiddenThemes))
		if len(hiddenRepos) > 0 {
			notice += fmt.Sprintf(" (%d repo%s dropped entirely: %s)",
				len(hiddenRepos), plural(len(hiddenRepos)), strings.Join(hiddenRepos, ", "))
		}
		notice += ". Re-run with --include-routine to include them."
		fmt.Fprintln(out, notice)
	}

	// Write a companion plain-voice summary file. A failure here shouldn't
	// fail the run — the per-repo report is the primary artifact.
	summaryPath := deriveSummaryPath(reportPath, timestamp)
	if err := writeSummary(ctx, provider, accs, summaryPath, timestamp); err != nil {
		fmt.Fprintf(out, "  (summary skipped: %v)\n", err)
	} else {
		fmt.Fprintf(out, "Wrote %s\n", summaryPath)
	}
	return nil
}

// deriveSummaryPath returns the path for the companion summary file. If the
// report was auto-named we mirror the timestamp; if the user passed -o we
// place the summary alongside it (foo.json → foo-summary.md). The summary
// is always plain Markdown prose (written by writeSummary), regardless of
// the main report's --format, so its extension is always .md — never
// inherited from the report path.
func deriveSummaryPath(reportPath string, timestamp time.Time) string {
	dir, base := filepath.Split(reportPath)
	if strings.HasPrefix(base, "gitbrag-report-") {
		return filepath.Join(dir, fmt.Sprintf("gitbrag-summary-%s.md", timestamp.Format("20060102-150405")))
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	return filepath.Join(dir, stem+"-summary.md")
}

func writeSummary(ctx context.Context, provider llm.Provider, accs []model.Accomplishment, path string, timestamp time.Time) error {
	prompt, err := llm.BuildSummaryPrompt(accs)
	if err != nil {
		return err
	}
	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		Prompt:     prompt,
		JSONSchema: llm.SummarySchema(),
	})
	if err != nil {
		return err
	}
	text, err := llm.DecodeSummary(resp.Text)
	if err != nil {
		return err
	}
	if text == "" {
		return fmt.Errorf("LLM returned an empty summary")
	}

	body := fmt.Sprintf("# Summary\n*Generated %s*\n\n%s\n", timestamp.Format(dateLayout), text)
	return os.WriteFile(path, []byte(body), 0o644)
}

// runClusteringPass groups similar cross-repo themes and re-synthesizes each
// multi-repo group into a single merged accomplishment. Failures per group are
// non-fatal: that group falls back to its original separate accomplishments.
func runClusteringPass(ctx context.Context, out io.Writer, provider llm.Provider, accs []model.Accomplishment) []model.Accomplishment {
	groups := clustering.GroupAccomplishments(accs)

	multiCount := 0
	for _, g := range groups {
		if len(g) > 1 {
			multiCount++
		}
	}
	if multiCount == 0 {
		return accs // nothing to cluster
	}
	fmt.Fprintf(out, "\nClustering: %d cross-repo group%s found — re-synthesizing...\n", multiCount, plural(multiCount))

	var result []model.Accomplishment
	for _, g := range groups {
		if len(g) == 1 {
			result = append(result, g[0])
			continue
		}
		merged, err := mergeAccomplishmentGroup(ctx, provider, g)
		if err != nil {
			// Non-fatal: keep the originals.
			fmt.Fprintf(out, "  (merge skipped for %q: %v — keeping separate)\n", g[0].Title, err)
			result = append(result, g...)
			continue
		}
		repoNames := make([]string, len(g))
		for i, a := range g {
			if len(a.Cluster.Repos) > 0 {
				repoNames[i] = filepath.Base(a.Cluster.Repos[0])
			}
		}
		fmt.Fprintf(out, "  merged %d themes (%s) → %q\n", len(g), strings.Join(repoNames, " + "), merged.Title)
		result = append(result, merged)
	}
	return result
}

func mergeAccomplishmentGroup(ctx context.Context, provider llm.Provider, group []model.Accomplishment) (model.Accomplishment, error) {
	prompt, err := llm.BuildMergePrompt(group)
	if err != nil {
		return model.Accomplishment{}, err
	}
	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		Prompt:     prompt,
		JSONSchema: llm.MergeSchema(),
	})
	if err != nil {
		return model.Accomplishment{}, err
	}
	theme, err := llm.DecodeMerge(resp.Text)
	if err != nil {
		return model.Accomplishment{}, err
	}
	return model.Accomplishment{
		Cluster:      clustering.BuildMergedCluster(group),
		Title:        theme.Title,
		Narrative:    theme.Narrative,
		KeyWork:      clustering.MergeKeyWork(group),
		Impact:       theme.Impact,
		FileAreas:    clustering.MergeFileAreas(group),
		ResumeBullet: theme.ResumeBullet,
		EvidenceRefs: clustering.MergeEvidenceRefs(group),
		Confidence:   clustering.AverageConfidence(group),
		Significance: clustering.MaxSignificance(group),
	}, nil
}

// refineAccomplishment regenerates a single accomplishment incorporating
// free-text engineer feedback gathered during --interactive review. The
// Cluster (repos/dates/contributions) is preserved unchanged — only the
// LLM-synthesized fields are replaced.
func refineAccomplishment(ctx context.Context, provider llm.Provider, a model.Accomplishment, feedback string) (model.Accomplishment, error) {
	prompt, err := llm.BuildRefinePrompt(a, feedback)
	if err != nil {
		return model.Accomplishment{}, err
	}
	resp, err := provider.Complete(ctx, llm.CompletionRequest{
		Prompt:     prompt,
		JSONSchema: llm.RefineSchema(),
	})
	if err != nil {
		return model.Accomplishment{}, err
	}
	b, err := llm.DecodeRefine(resp.Text)
	if err != nil {
		return model.Accomplishment{}, err
	}
	revised := a
	revised.Title = b.Title
	revised.Narrative = b.Narrative
	revised.KeyWork = b.KeyWork
	revised.Impact = b.Impact
	revised.FileAreas = b.FileAreas
	revised.ResumeBullet = b.ResumeBullet
	revised.EvidenceRefs = b.EvidenceRefs
	revised.Confidence = b.Confidence
	revised.Significance = b.Significance
	return revised, nil
}

func firstDate(cs []model.Contribution) time.Time {
	var t time.Time
	for _, c := range cs {
		if t.IsZero() || c.Date.Before(t) {
			t = c.Date
		}
	}
	return t
}

func lastDate(cs []model.Contribution) time.Time {
	var t time.Time
	for _, c := range cs {
		if t.IsZero() || c.Date.After(t) {
			t = c.Date
		}
	}
	return t
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// parseDate parses YYYY-MM-DD into time.Time, returning the zero value for
// empty input. flag is the surfaced flag name for error messages.
func parseDate(flag, s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, nil
	}
	t, err := time.Parse(dateLayout, s)
	if err != nil {
		return time.Time{}, fmt.Errorf("%s: expected YYYY-MM-DD, got %q", flag, s)
	}
	return t, nil
}
