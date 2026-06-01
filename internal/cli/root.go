// Package cli wires up the Cobra command tree for the gitbrag binary.
// The root command implements the v0.1 MVP invocation: `gitbrag [PATHS...]`.
// Subcommands (scan, user, config, identity, cache) land in later milestones.
package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/discovery"
	"github.com/odebodeopeyemi/gitbrag/internal/extraction"
	"github.com/odebodeopeyemi/gitbrag/internal/identity"
	"github.com/odebodeopeyemi/gitbrag/internal/llm"
	"github.com/odebodeopeyemi/gitbrag/internal/model"
	"github.com/odebodeopeyemi/gitbrag/internal/output"
	"github.com/spf13/cobra"
)

const dateLayout = "2006-01-02"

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
	DryRun  bool     // build prompts and print them; never call the LLM (PRD §5.5.4 preview)
	Verbose bool
}

// Version is set by main from the linker-injected version string so that
// Cobra's built-in --version flag has something to print.
var Version = "dev"

// NewRootCmd builds the root Cobra command. runFn is the pipeline entrypoint
// invoked once flags have been parsed into Options; tests pass a stub.
func NewRootCmd(runFn func(*cobra.Command, *Options) error) *cobra.Command {
	opts := &Options{}

	cmd := &cobra.Command{
		Use:   "gitbrag [PATHS...]",
		Short: "Mine git history for forgotten engineering accomplishments",
		Long: `gitbrag analyzes commits you authored across one or more local git repositories
and generates STAR-format accomplishment bullets via an LLM (OpenAI by default,
or --llm ollama for a local model that keeps metadata on your machine).

v0.1 MVP: pass one or more repo paths. See gitbrag-PRD.md for the full design.`,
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
	f.StringVar(&opts.Since, "since", "", "only include commits on or after this date (YYYY-MM-DD)")
	f.StringVar(&opts.Until, "until", "", "only include commits on or before this date (YYYY-MM-DD)")
	f.StringSliceVar(&opts.Authors, "author", nil, "author email override; repeatable")
	f.StringVar(&opts.LLM, "llm", "openai", "LLM provider: openai (default) or ollama (local, privacy-conscious)")
	f.StringVar(&opts.Model, "model", "", "provider-specific model name (e.g. gpt-4o, gpt-4o-mini, llama3)")
	f.StringVar(&opts.OpenAIKey, "openai-key", "", "OpenAI API key (overrides $OPENAI_API_KEY)")
	f.BoolVar(&opts.EnrichFromGitHub, "enrich-from-github", false, "pull PR titles + descriptions via the GitHub API (recommended for teams that write good PRs but terse commits)")
	f.StringVar(&opts.GitHubToken, "github-token", "", "GitHub token for --enrich-from-github (overrides $GITHUB_TOKEN)")
	f.IntVar(&opts.ScanDepth, "scan-depth", 0, "max directory depth when a path is a folder of repos (default 3)")
	f.StringSliceVar(&opts.ScanExclude, "scan-exclude", nil, "additional directory names to skip when scanning folders; repeatable")
	f.StringVarP(&opts.Output, "output", "o", "", "output file path (default: gitbrag-report-{timestamp}.md)")
	f.BoolVar(&opts.DryRun, "dry-run", false, "build LLM prompts and print them to stdout; never call the LLM")
	f.BoolVarP(&opts.Verbose, "verbose", "v", false, "verbose logging")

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

// defaultRun is the production pipeline entrypoint. Currently chains
// discovery → identity → extraction. LLM synthesis (feat-006/007) and the
// Markdown renderer (feat-009) land next.
func defaultRun(cmd *cobra.Command, opts *Options) error {
	out := cmd.OutOrStdout()
	ctx := cmd.Context()

	since, err := parseDate("--since", opts.Since)
	if err != nil {
		return err
	}
	until, err := parseDate("--until", opts.Until)
	if err != nil {
		return err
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
		fmt.Fprintf(out, "gitbrag %s — analyzing %d repo(s) with %s/%s\n", Version, len(repos), provider.Name(), provider.Model())
	} else {
		fmt.Fprintf(out, "gitbrag %s — DRY RUN: previewing prompts for %d repo(s); LLM will NOT be called\n\n", Version, len(repos))
	}

	var accs []model.Accomplishment
	for _, r := range repos {
		email, err := identity.ForRepo(r)
		if err != nil {
			return err
		}
		contribs, err := extraction.Extract(ctx, extraction.Options{
			RepoPath: r,
			Emails:   []string{email},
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
				fmt.Fprintf(out, "--- %s (author: %s): 0 commits — no prompt to build ---\n\n", r, email)
				continue
			}
			prompt, err := llm.BuildRepoPrompt(r, contribs)
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "--- %s (author: %s, %d commits) ---\n", r, email, len(contribs))
			fmt.Fprintln(out, prompt)
			continue
		}

		if len(contribs) == 0 {
			fmt.Fprintf(out, "  - %s  (author: %s): 0 commits — skipping\n", r, email)
			continue
		}
		prompt, err := llm.BuildRepoPrompt(r, contribs)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "  - %s  (author: %s, %d commits) → asking %s ...\n", r, email, len(contribs), provider.Name())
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
		if len(bullets) == 0 {
			fmt.Fprintf(out, "    (LLM returned no themes for %s)\n", r)
			continue
		}
		cluster := model.Cluster{
			Name:          r,
			Repos:         []string{r},
			StartDate:     firstDate(contribs),
			EndDate:       lastDate(contribs),
			Contributions: contribs,
		}
		for _, b := range bullets {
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
			})
		}
		fmt.Fprintf(out, "    %d theme%s extracted\n", len(bullets), plural(len(bullets)))
	}

	if opts.DryRun {
		return nil
	}
	if len(accs) == 0 {
		fmt.Fprintln(out, "No accomplishments generated (no matching commits in any repo).")
		return nil
	}

	reportPath := opts.Output
	if reportPath == "" {
		reportPath = fmt.Sprintf("gitbrag-report-%s.md", time.Now().Format("20060102-150405"))
	}
	f, err := os.Create(reportPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", reportPath, err)
	}
	defer f.Close()

	report := output.MarkdownReport{
		GeneratedAt:     time.Now(),
		Accomplishments: accs,
	}
	if err := report.Render(f); err != nil {
		return fmt.Errorf("render report: %w", err)
	}
	fmt.Fprintf(out, "\nWrote %s (%d accomplishment%s)\n", reportPath, len(accs), plural(len(accs)))
	return nil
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
