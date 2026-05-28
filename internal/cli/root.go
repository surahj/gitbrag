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
	OpenAIKey string // overrides OPENAI_API_KEY env var
	Output    string // output file path; empty = auto-name gitbrag-report-{timestamp}.md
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

	repos, err := discovery.FromPaths(opts.Paths)
	if err != nil {
		return err
	}

	if opts.DryRun {
		fmt.Fprintf(out, "gitbrag %s — DRY RUN: previewing prompts for %d repo(s); LLM will NOT be called\n\n", Version, len(repos))
	} else {
		fmt.Fprintf(out, "gitbrag %s — analyzing %d repo(s)\n", Version, len(repos))
	}

	total := 0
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
		total += len(contribs)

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

		fmt.Fprintf(out, "  - %s  (author: %s, commits: %d)\n", r, email, len(contribs))
	}

	if !opts.DryRun {
		fmt.Fprintf(out, "extracted %d total commit(s); LLM and output stages not wired yet (feat-009 onward).\n", total)
	}
	return nil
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
