package cli

import (
	"bytes"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/spf13/cobra"
)

func TestRootCmd_ParsesAllFlags(t *testing.T) {
	var got *Options
	cmd := NewRootCmd(func(_ *cobra.Command, o *Options) error {
		got = o
		return nil
	})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{
		"/tmp/repo-a", "/tmp/repo-b",
		"--since", "2024-01-01",
		"--until", "2025-12-31",
		"--author", "me@a.com",
		"--author", "me@b.com",
		"--llm", "ollama",
		"--model", "gpt-4o",
		"--openai-key", "sk-flag",
		"--scan-depth", "5",
		"--scan-exclude", "experiments",
		"--scan-exclude", "playground",
		"-o", "out.md",
		"--dry-run",
		"-v",
	})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got == nil {
		t.Fatal("runFn was not invoked")
	}

	want := Options{
		Paths:       []string{"/tmp/repo-a", "/tmp/repo-b"},
		Since:       "2024-01-01",
		Until:       "2025-12-31",
		Authors:     []string{"me@a.com", "me@b.com"},
		LLM:         "ollama",
		Model:       "gpt-4o",
		OpenAIKey:   "sk-flag",
		ScanDepth:   5,
		ScanExclude: []string{"experiments", "playground"},
		Output:      "out.md",
		DryRun:      true,
		Verbose:     true,
	}
	if !equalOptions(*got, want) {
		t.Errorf("options mismatch\n got: %+v\nwant: %+v", *got, want)
	}
}

func TestDefaultRun_IncludesWholeUntilDay(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	dir := t.TempDir()
	t.Chdir(dir)
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatal(err)
	}
	const email = "fixture@example.invalid"
	start := time.Date(2024, time.February, 29, 0, 0, 0, 0, time.UTC)
	cases := []struct {
		message string
		when    time.Time
		want    bool
	}{
		{"before-window", start.Add(-time.Second), false},
		{"first-in-window", start, true},
		{"last-in-window", start.AddDate(0, 0, 1).Add(-time.Second), true},
		{"after-window", start.AddDate(0, 0, 1), false},
	}
	for _, c := range cases {
		sig := &object.Signature{Name: "Fixture", Email: email, When: c.when}
		if _, err := wt.Commit(c.message, &git.CommitOptions{Author: sig, Committer: sig, AllowEmptyCommits: true}); err != nil {
			t.Fatal(err)
		}
	}

	var out bytes.Buffer
	cmd := NewRootCmd(defaultRun)
	cmd.SetOut(&out)
	cmd.SetArgs([]string{dir, "--dry-run", "--author", email, "--since", "2024-02-29", "--until", "2024-02-29"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := strings.Contains(out.String(), c.message); got != c.want {
			t.Errorf("prompt contains %q: got %t, want %t", c.message, got, c.want)
		}
	}
}

func TestRootCmd_RequiresAtLeastOnePath(t *testing.T) {
	cmd := NewRootCmd(func(*cobra.Command, *Options) error { return nil })
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{})

	if err := cmd.Execute(); err == nil {
		t.Fatal("expected error when no paths provided, got nil")
	}
}

func TestRootCmd_Defaults(t *testing.T) {
	var got *Options
	cmd := NewRootCmd(func(_ *cobra.Command, o *Options) error {
		got = o
		return nil
	})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"/tmp/repo"})

	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.LLM != "openai" {
		t.Errorf("default --llm = %q, want %q (OpenAI is the default per user direction; PRD inverted)", got.LLM, "openai")
	}
	if got.Verbose {
		t.Error("default --verbose should be false")
	}
	if got.DryRun {
		t.Error("default --dry-run should be false")
	}
	if got.Output != "" {
		t.Errorf("default --output should be empty, got %q", got.Output)
	}
}

func TestRootCmd_FormatDefaultsToMarkdown(t *testing.T) {
	var got *Options
	cmd := NewRootCmd(func(_ *cobra.Command, o *Options) error {
		got = o
		return nil
	})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"/tmp/repo"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Format != "markdown" {
		t.Errorf("default --format = %q, want %q", got.Format, "markdown")
	}
}

func TestRootCmd_FormatFlagParses(t *testing.T) {
	var got *Options
	cmd := NewRootCmd(func(_ *cobra.Command, o *Options) error {
		got = o
		return nil
	})
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"/tmp/repo", "--format", "json", "--dry-run"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got.Format != "json" {
		t.Errorf("--format = %q, want %q", got.Format, "json")
	}
}

func TestRootCmd_InvalidFormatRejected(t *testing.T) {
	// Exercises defaultRun's own validation (not just flag parsing) — the
	// --format check runs before discovery/LLM, so --dry-run against this
	// repo (a real git repo) is a safe, fast way to reach it.
	cmd := NewRootCmd(defaultRun)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{".", "--format", "xml", "--dry-run"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error for invalid --format value, got nil")
	}
	if !strings.Contains(err.Error(), "--format") {
		t.Errorf("expected error to mention --format, got: %v", err)
	}
}

func equalOptions(a, b Options) bool {
	if a.Since != b.Since || a.Until != b.Until || a.LLM != b.LLM ||
		a.Model != b.Model || a.OpenAIKey != b.OpenAIKey || a.Output != b.Output ||
		a.ScanDepth != b.ScanDepth ||
		a.DryRun != b.DryRun || a.Verbose != b.Verbose {
		return false
	}
	if !equalStrings(a.Paths, b.Paths) || !equalStrings(a.Authors, b.Authors) ||
		!equalStrings(a.ScanExclude, b.ScanExclude) {
		return false
	}
	return true
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestDefaultRun_ConfigFileAppliesBeforeFlagValidation(t *testing.T) {
	// Proves config.Load + applyConfig actually feed defaultRun: a bad
	// --format value set only via ./.gitbrag.yaml (no flag, no env) must
	// still trip the format validation. Format validation runs before
	// discovery, so the path arg never needs to resolve to a real repo.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".gitbrag.yaml", []byte("format: xml\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCmd(defaultRun)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	cmd.SetArgs([]string{"/nonexistent", "--dry-run"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected error from invalid format set via .gitbrag.yaml, got nil")
	}
	if !strings.Contains(err.Error(), "--format") {
		t.Errorf("expected error to mention --format, got: %v", err)
	}
}

func TestDefaultRun_ExplicitFlagOverridesConfigFile(t *testing.T) {
	// The inverse: a valid --format flag must win over a conflicting (also
	// valid but different) value in .gitbrag.yaml.
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	if err := os.WriteFile(".gitbrag.yaml", []byte("format: json\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	cmd := NewRootCmd(defaultRun)
	cmd.SetOut(&bytes.Buffer{})
	cmd.SetErr(&bytes.Buffer{})
	// markdown is valid, dry-run never reaches discovery's path check for
	// format errors — but it DOES reach discovery for path resolution, so
	// use "." (this temp dir, not a git repo) and expect a discovery error
	// rather than a format error, proving format validation passed.
	cmd.SetArgs([]string{".", "--format", "markdown", "--dry-run"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("expected discovery error for non-git-repo path")
	}
	if strings.Contains(err.Error(), "--format") {
		t.Errorf("flag should have overridden config's format:json, but got format error: %v", err)
	}
}

func TestDeriveSummaryPath_AutoNamed(t *testing.T) {
	ts := time.Date(2026, 6, 16, 9, 30, 0, 0, time.UTC)
	got := deriveSummaryPath("gitbrag-report-20260616-093000.md", ts)
	want := "gitbrag-summary-20260616-093000.md"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestDeriveSummaryPath_CustomOutputMarkdown(t *testing.T) {
	got := deriveSummaryPath("out.md", time.Now())
	if got != "out-summary.md" {
		t.Errorf("got %q, want %q", got, "out-summary.md")
	}
}

func TestDeriveSummaryPath_AlwaysMarkdownRegardlessOfReportExt(t *testing.T) {
	// Regression: the summary file is always plain-Markdown prose
	// (writeSummary), so it must always get a .md extension even when the
	// main report uses --format json (foo.json) — never foo-summary.json.
	cases := map[string]string{
		"foo.json": "foo-summary.md",
		"foo.md":   "foo-summary.md",
		"foo":      "foo-summary.md",
	}
	for in, want := range cases {
		if got := deriveSummaryPath(in, time.Now()); got != want {
			t.Errorf("deriveSummaryPath(%q) = %q, want %q", in, got, want)
		}
	}
}
