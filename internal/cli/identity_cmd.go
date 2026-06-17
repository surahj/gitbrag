package cli

import (
	"fmt"
	"strings"

	"github.com/odebodeopeyemi/gitbrag/internal/identity"
	"github.com/spf13/cobra"
)

// newIdentityCmd builds the `gitbrag identity` subcommand tree.
func newIdentityCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "identity",
		Short: "Manage saved email aliases (~/.gitbrag/identity.yaml) so gitbrag recognizes you across multiple emails",
	}
	cmd.AddCommand(newIdentityAddCmd(), newIdentityListCmd(), newIdentityRemoveCmd())
	return cmd
}

func newIdentityAddCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "add <email>",
		Short: "Add an email alias — commits authored under it count as yours",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			aliases, err := identity.AddAlias(args[0])
			if err != nil {
				return err
			}
			note := ""
			if identity.IsGitHubNoReply(args[0]) {
				note = " (recognized as a GitHub no-reply address)"
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Added %s%s.\nAliases: %s\n", args[0], note, strings.Join(aliases, ", "))
			return nil
		},
	}
}

func newIdentityListCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "list",
		Short: "List saved email aliases",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			aliases, err := identity.LoadAliases()
			if err != nil {
				return err
			}
			if len(aliases) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "No aliases saved. Use `gitbrag identity add <email>`.")
				return nil
			}
			for _, a := range aliases {
				fmt.Fprintln(cmd.OutOrStdout(), a)
			}
			return nil
		},
	}
}

func newIdentityRemoveCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "remove <email>",
		Short: "Remove a saved email alias",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			aliases, err := identity.RemoveAlias(args[0])
			if err != nil {
				return err
			}
			remaining := "none"
			if len(aliases) > 0 {
				remaining = strings.Join(aliases, ", ")
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Removed %s.\nRemaining aliases: %s\n", args[0], remaining)
			return nil
		},
	}
}
