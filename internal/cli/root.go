// Package cli wires up the Cobra command tree for the gitbrag binary.
// The root command implements the v0.1 MVP invocation: `gitbrag [PATHS...]`.
// Subcommands (scan, user, config, identity, cache) land in later milestones.
package cli

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"
)

// Options is the parsed, validated form of every shared flag on the root
// command. Downstream packages (extraction, llm, output) consume this struct
// rather than reading flag state directly.
type Options struct {
	Paths   []string // positional args — repo paths to analyze (v0.1 requires ≥1)
	Since   string   // YYYY-MM-DD; empty = no lower bound
	Until   string   // YYYY-MM-DD; empty = no upper bound
	Authors []string // override identities; empty = auto-detect from ~/.gitconfig
	LLM     string   // "ollama" (v0.1 default) or "openai" (v0.2)
	Model   string   // provider-specific model name; empty = provider default
	Output  string   // output file path; empty = auto-name gitbrag-report-{timestamp}.md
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
and generates STAR-format accomplishment bullets via an LLM (Ollama by default).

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
	f.StringVar(&opts.LLM, "llm", "ollama", "LLM provider: ollama (default) or openai")
	f.StringVar(&opts.Model, "model", "", "provider-specific model name (e.g. llama3, gpt-4o)")
	f.StringVarP(&opts.Output, "output", "o", "", "output file path (default: gitbrag-report-{timestamp}.md)")
	f.BoolVarP(&opts.Verbose, "verbose", "v", false, "verbose logging")

	return cmd
}

// Execute parses os.Args and runs the root command. main calls this.
func Execute(stderr io.Writer) int {
	cmd := NewRootCmd(defaultRun)
	cmd.SetErr(stderr)
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(stderr, "gitbrag:", err)
		return 1
	}
	return 0
}

// defaultRun is the production pipeline entrypoint. Until feat-003 lands it
// just echoes the parsed options so end-to-end flag plumbing is observable.
func defaultRun(cmd *cobra.Command, opts *Options) error {
	fmt.Fprintf(cmd.OutOrStdout(), "gitbrag %s — pipeline not wired yet (feat-003 onward).\n", Version)
	fmt.Fprintf(cmd.OutOrStdout(), "  paths:   %v\n", opts.Paths)
	fmt.Fprintf(cmd.OutOrStdout(), "  since:   %q\n", opts.Since)
	fmt.Fprintf(cmd.OutOrStdout(), "  until:   %q\n", opts.Until)
	fmt.Fprintf(cmd.OutOrStdout(), "  authors: %v\n", opts.Authors)
	fmt.Fprintf(cmd.OutOrStdout(), "  llm:     %s (model=%q)\n", opts.LLM, opts.Model)
	fmt.Fprintf(cmd.OutOrStdout(), "  output:  %q\n", opts.Output)
	fmt.Fprintf(cmd.OutOrStdout(), "  verbose: %v\n", opts.Verbose)
	return nil
}
