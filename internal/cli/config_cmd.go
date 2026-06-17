package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/odebodeopeyemi/gitbrag/internal/config"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"
)

// configInitTemplate is written by `gitbrag config init`. Every key is
// commented out at its flag default — the user uncomments and edits what
// they want to override globally.
const configInitTemplate = `# gitbrag global config.
# Precedence: CLI flags > env (GITBRAG_*) > ./.gitbrag.yaml > this file > built-in defaults.
# Uncomment and edit any key below to set a project-wide default.
#
# llm: openai
# model: gpt-4o-mini
# min-significance: notable
# include-routine: false
# format: markdown
# scan-exclude: [experiments, playground]
# enrich-from-github: false
`

// newConfigCmd builds the `gitbrag config` subcommand tree.
func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Manage gitbrag's global config file (~/.gitbrag/config.yaml)",
	}
	cmd.AddCommand(newConfigInitCmd(), newConfigGetCmd(), newConfigSetCmd())
	return cmd
}

func newConfigInitCmd() *cobra.Command {
	var force bool
	cmd := &cobra.Command{
		Use:   "init",
		Short: "Create ~/.gitbrag/config.yaml with commented-out defaults",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			path := config.GlobalPath()
			if _, err := os.Stat(path); err == nil && !force {
				return fmt.Errorf("%s already exists (use --force to overwrite)", path)
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
			}
			if err := os.WriteFile(path, []byte(configInitTemplate), 0o644); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Wrote %s\n", path)
			return nil
		},
	}
	cmd.Flags().BoolVar(&force, "force", false, "overwrite an existing config file")
	return cmd
}

func newConfigGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <key>",
		Short: "Print a key's resolved value (env + project + global config; not CLI flags)",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			v, err := config.LoadFiles()
			if err != nil {
				return err
			}
			key := args[0]
			if !v.IsSet(key) {
				fmt.Fprintf(cmd.OutOrStdout(), "%s is not set\n", key)
				return nil
			}
			fmt.Fprintln(cmd.OutOrStdout(), v.Get(key))
			return nil
		},
	}
}

func newConfigSetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "set <key> <value>",
		Short: "Set a key in ~/.gitbrag/config.yaml",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			path := config.GlobalPath()
			data := map[string]any{}
			if b, err := os.ReadFile(path); err == nil {
				if err := yaml.Unmarshal(b, &data); err != nil {
					return fmt.Errorf("parse existing %s: %w", path, err)
				}
			} else if !os.IsNotExist(err) {
				return fmt.Errorf("read %s: %w", path, err)
			}

			data[args[0]] = args[1]

			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
			}
			out, err := marshalSorted(data)
			if err != nil {
				return fmt.Errorf("encode %s: %w", path, err)
			}
			if err := os.WriteFile(path, out, 0o644); err != nil {
				return fmt.Errorf("write %s: %w", path, err)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Set %s = %s in %s\n", args[0], args[1], path)
			return nil
		},
	}
}

// marshalSorted writes data as YAML with keys in stable sorted order, so
// repeated `config set` calls produce minimal, predictable diffs.
func marshalSorted(data map[string]any) ([]byte, error) {
	keys := make([]string, 0, len(data))
	for k := range data {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var node yaml.Node
	node.Kind = yaml.MappingNode
	for _, k := range keys {
		var keyNode, valNode yaml.Node
		if err := keyNode.Encode(k); err != nil {
			return nil, err
		}
		if err := valNode.Encode(data[k]); err != nil {
			return nil, err
		}
		node.Content = append(node.Content, &keyNode, &valNode)
	}
	return yaml.Marshal(&node)
}
