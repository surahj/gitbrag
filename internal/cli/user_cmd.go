package cli

import (
	"fmt"
	"os"
	"strings"

	"github.com/odebodeopeyemi/gitbrag/internal/discovery"
	"github.com/odebodeopeyemi/gitbrag/internal/identity"
	"github.com/spf13/cobra"
)

// newUserCmd builds `gitbrag user <handle>` (feat-012) — GitHub user mode.
// Instead of requiring local repo paths, it discovers handle's public
// GitHub repos, clones them to a temp directory, and feeds the clones
// through the EXACT SAME pipeline as the path-based root command (runFn,
// normally defaultRun) by populating opts.Paths and
// opts.GitHubIdentityEmails before delegating — no pipeline logic is
// duplicated.
func newUserCmd(opts *Options, runFn func(*cobra.Command, *Options) error) *cobra.Command {
	var token string
	var includeForks bool
	var maxRepos int

	cmd := &cobra.Command{
		Use:   "user <handle>",
		Short: "Analyze a GitHub user's public repos instead of local paths",
		Long: `gitbrag user <handle> discovers all public repositories owned by a GitHub
user, clones them to a temporary directory (cleaned up after the run), and
runs the same accomplishment pipeline as the path-based command. Forks are
excluded by default (--include-forks to include them).

Identity is resolved automatically: the account's GitHub no-reply commit
address, its public profile email (if set), and every alias saved via
'gitbrag identity add' are unioned together — no --author needed.

v1 scope: public repos only. Private repos already work via the path-based
command against a local clone.`,
		Args: cobra.ExactArgs(1),
		RunE: func(c *cobra.Command, args []string) error {
			if runFn == nil {
				return fmt.Errorf("pipeline not wired yet")
			}
			handle := strings.TrimPrefix(args[0], "@")
			if token == "" {
				token = os.Getenv("GITHUB_TOKEN")
			}
			if token == "" {
				return fmt.Errorf("gitbrag user needs a GitHub token: set GITHUB_TOKEN or pass --token")
			}

			out := c.OutOrStdout()
			ctx := c.Context()
			fmt.Fprintf(out, "Discovering %s's public repos on GitHub...\n", handle)

			paths, ghUser, cleanup, err := discovery.FromGitHubUser(ctx, handle, token, discovery.GitHubUserOptions{
				IncludeForks: includeForks,
				MaxRepos:     maxRepos,
			})
			if err != nil {
				return err
			}
			defer cleanup()
			if len(paths) == 0 {
				fmt.Fprintf(out, "No repos found for %s (after excluding forks).\n", handle)
				return nil
			}
			fmt.Fprintf(out, "Cloned %d repo%s\n", len(paths), plural(len(paths)))

			emails, err := identity.ForGitHubUser(ghUser.GetID(), ghUser.GetLogin(), ghUser.GetEmail(), nil)
			if err != nil {
				return err
			}

			opts.Paths = paths
			opts.GitHubIdentityEmails = emails
			opts.GitHubToken = token
			return runFn(c, opts)
		},
	}

	cmd.Flags().StringVar(&token, "token", "", "GitHub token (overrides $GITHUB_TOKEN)")
	cmd.Flags().BoolVar(&includeForks, "include-forks", false, "include forked repositories")
	cmd.Flags().IntVar(&maxRepos, "max-repos", 0, "cap on repos to analyze; 0 = no cap")
	bindPipelineFlags(cmd.Flags(), opts)

	return cmd
}
