package config

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/spf13/pflag"
)

// withHome points $HOME at a fresh temp dir so GlobalPath() is hermetic.
func withHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	return home
}

// writeGlobalConfig writes ~/.gitbrag/config.yaml under the test's $HOME.
func writeGlobalConfig(t *testing.T, home, content string) {
	t.Helper()
	dir := filepath.Join(home, ".gitbrag")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestLoadFiles_NoFilesNoError(t *testing.T) {
	withHome(t)
	t.Chdir(t.TempDir())
	v, err := LoadFiles()
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	if v.GetString("llm") != "" {
		t.Errorf("expected empty (no config), got %q", v.GetString("llm"))
	}
}

func TestLoadFiles_GlobalConfigMerged(t *testing.T) {
	home := withHome(t)
	writeGlobalConfig(t, home, "llm: ollama\nmin-significance: headline\n")
	t.Chdir(t.TempDir())

	v, err := LoadFiles()
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	if v.GetString("llm") != "ollama" {
		t.Errorf("llm = %q, want ollama", v.GetString("llm"))
	}
	if v.GetString("min-significance") != "headline" {
		t.Errorf("min-significance = %q, want headline", v.GetString("min-significance"))
	}
}

func TestLoadFiles_ProjectOverridesGlobal(t *testing.T) {
	home := withHome(t)
	writeGlobalConfig(t, home, "llm: ollama\nmin-significance: headline\n")

	projectDir := t.TempDir()
	t.Chdir(projectDir)
	if err := os.WriteFile(ProjectFile, []byte("llm: openai\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	v, err := LoadFiles()
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	if v.GetString("llm") != "openai" {
		t.Errorf("llm = %q, want openai (project should override global)", v.GetString("llm"))
	}
	// Key only present in global config should survive the merge.
	if v.GetString("min-significance") != "headline" {
		t.Errorf("min-significance = %q, want headline (inherited from global)", v.GetString("min-significance"))
	}
}

func TestLoadFiles_EnvOverridesConfig(t *testing.T) {
	home := withHome(t)
	writeGlobalConfig(t, home, "llm: ollama\n")
	t.Chdir(t.TempDir())
	t.Setenv("GITBRAG_LLM", "openai")

	v, err := LoadFiles()
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}
	if v.GetString("llm") != "openai" {
		t.Errorf("llm = %q, want openai (env should override config file)", v.GetString("llm"))
	}
}

func TestLoad_FlagOverridesEverything(t *testing.T) {
	home := withHome(t)
	writeGlobalConfig(t, home, "llm: ollama\n")
	t.Chdir(t.TempDir())
	t.Setenv("GITBRAG_LLM", "openai")

	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	var llm string
	flags.StringVar(&llm, "llm", "openai-default", "")
	if err := flags.Parse([]string{"--llm", "from-flag"}); err != nil {
		t.Fatal(err)
	}

	v, err := Load(flags)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if v.GetString("llm") != "from-flag" {
		t.Errorf("llm = %q, want from-flag (explicit flag beats env+config)", v.GetString("llm"))
	}
}

func TestLoad_UnchangedFlagFallsThroughToConfig(t *testing.T) {
	home := withHome(t)
	writeGlobalConfig(t, home, "llm: ollama\n")
	t.Chdir(t.TempDir())

	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	var llm string
	flags.StringVar(&llm, "llm", "openai-default", "")
	if err := flags.Parse(nil); err != nil { // flag not passed — stays at its default, .Changed == false
		t.Fatal(err)
	}

	v, err := Load(flags)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if v.GetString("llm") != "ollama" {
		t.Errorf("llm = %q, want ollama (config should win when flag untouched)", v.GetString("llm"))
	}
}

func TestLoad_DefaultWhenNothingSet(t *testing.T) {
	withHome(t)
	t.Chdir(t.TempDir())

	flags := pflag.NewFlagSet("test", pflag.ContinueOnError)
	var llm string
	flags.StringVar(&llm, "llm", "openai-default", "")
	if err := flags.Parse(nil); err != nil {
		t.Fatal(err)
	}

	v, err := Load(flags)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if v.GetString("llm") != "openai-default" {
		t.Errorf("llm = %q, want openai-default (flag's own default)", v.GetString("llm"))
	}
}

func TestGlobalPath_UnderHome(t *testing.T) {
	home := withHome(t)
	got := GlobalPath()
	want := filepath.Join(home, ".gitbrag", "config.yaml")
	if got != want {
		t.Errorf("GlobalPath() = %q, want %q", got, want)
	}
}
