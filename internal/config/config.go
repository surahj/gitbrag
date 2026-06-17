// Package config implements gitbrag's layered configuration: CLI flags >
// env vars (GITBRAG_*) > ./.gitbrag.yaml (project-local) > ~/.gitbrag/config.yaml
// (global) > built-in flag defaults. Config keys match flag names exactly
// (kebab-case, e.g. "min-significance").
package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/pflag"
	"github.com/spf13/viper"
)

// ProjectFile is the project-local config file, resolved relative to the
// current working directory.
const ProjectFile = ".gitbrag.yaml"

// GlobalPath returns the user-level config file: ~/.gitbrag/config.yaml.
func GlobalPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".gitbrag", "config.yaml")
	}
	return filepath.Join(home, ".gitbrag", "config.yaml")
}

// LoadFiles merges the global and project config files (project overrides
// global for any shared key) and layers GITBRAG_* env vars on top. It does
// not know about CLI flags — callers that need full flag precedence should
// use Load instead. A missing config file is not an error.
func LoadFiles() (*viper.Viper, error) {
	v := viper.New()
	v.SetConfigType("yaml")

	if err := mergeFile(v, GlobalPath()); err != nil {
		return nil, err
	}
	if err := mergeFile(v, ProjectFile); err != nil {
		return nil, err
	}

	v.SetEnvPrefix("GITBRAG")
	v.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	v.AutomaticEnv()

	return v, nil
}

// Load returns a Viper instance resolving the full precedence chain: CLI
// flags (from flags, already parsed) > env > ./.gitbrag.yaml >
// ~/.gitbrag/config.yaml > each flag's built-in default.
func Load(flags *pflag.FlagSet) (*viper.Viper, error) {
	v, err := LoadFiles()
	if err != nil {
		return nil, err
	}
	if err := v.BindPFlags(flags); err != nil {
		return nil, err
	}
	return v, nil
}

// mergeFile merges path into v if it exists. A missing file is silently
// skipped; any other read/parse error is returned.
func mergeFile(v *viper.Viper, path string) error {
	v.SetConfigFile(path)
	err := v.MergeInConfig()
	if err == nil {
		return nil
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if _, ok := errors.AsType[viper.ConfigFileNotFoundError](err); ok {
		return nil
	}
	return err
}
