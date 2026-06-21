package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestUserCmd_NoTokenErrors(t *testing.T) {
	// The token check runs before any network call, so this is hermetic.
	t.Setenv("GITHUB_TOKEN", "")
	opts := &Options{}
	cmd := newUserCmd(opts, func(*cobra.Command, *Options) error { return nil })
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"octocat"})

	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error when no token is available")
	}
	if !strings.Contains(err.Error(), "token") {
		t.Errorf("expected error to mention token, got: %v", err)
	}
}

func TestUserCmd_RequiresExactlyOneArg(t *testing.T) {
	opts := &Options{}
	cmd := newUserCmd(opts, func(*cobra.Command, *Options) error { return nil })
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no handle is given")
	}
}

func TestUserCmd_RegistersSharedPipelineFlags(t *testing.T) {
	opts := &Options{}
	cmd := newUserCmd(opts, func(*cobra.Command, *Options) error { return nil })
	for _, name := range []string{"since", "until", "llm", "model", "format", "min-significance", "dry-run", "verbose"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("expected shared flag --%s to be registered on `gitbrag user`", name)
		}
	}
	if cmd.Flags().Lookup("author") != nil {
		t.Error("--author should NOT be registered on `gitbrag user` — identity is derived from the GitHub handle")
	}
	if cmd.Flags().Lookup("scan-depth") != nil {
		t.Error("--scan-depth should NOT be registered on `gitbrag user` — clone paths are already concrete repos")
	}
}

func TestUserCmd_RegistersUserOnlyFlags(t *testing.T) {
	opts := &Options{}
	cmd := newUserCmd(opts, func(*cobra.Command, *Options) error { return nil })
	for _, name := range []string{"token", "include-forks", "max-repos"} {
		if cmd.Flags().Lookup(name) == nil {
			t.Errorf("expected --%s to be registered on `gitbrag user`", name)
		}
	}
}
