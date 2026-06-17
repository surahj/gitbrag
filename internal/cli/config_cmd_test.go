package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func withTestHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Chdir(t.TempDir())
	return home
}

func runConfigCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newConfigCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestConfigInit_CreatesFile(t *testing.T) {
	home := withTestHome(t)
	out, err := runConfigCmd(t, "init")
	if err != nil {
		t.Fatalf("config init: %v\n%s", err, out)
	}
	path := filepath.Join(home, ".gitbrag", "config.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("expected %s to exist: %v", path, err)
	}
}

func TestConfigInit_RefusesToOverwriteWithoutForce(t *testing.T) {
	withTestHome(t)
	if _, err := runConfigCmd(t, "init"); err != nil {
		t.Fatalf("first init: %v", err)
	}
	_, err := runConfigCmd(t, "init")
	if err == nil {
		t.Fatal("expected error on second init without --force")
	}
}

func TestConfigInit_ForceOverwrites(t *testing.T) {
	withTestHome(t)
	if _, err := runConfigCmd(t, "init"); err != nil {
		t.Fatalf("first init: %v", err)
	}
	if _, err := runConfigCmd(t, "init", "--force"); err != nil {
		t.Fatalf("forced init: %v", err)
	}
}

func TestConfigSet_ThenGet(t *testing.T) {
	withTestHome(t)
	if _, err := runConfigCmd(t, "set", "llm", "ollama"); err != nil {
		t.Fatalf("config set: %v", err)
	}
	out, err := runConfigCmd(t, "get", "llm")
	if err != nil {
		t.Fatalf("config get: %v", err)
	}
	if strings.TrimSpace(out) != "ollama" {
		t.Errorf("got %q, want %q", strings.TrimSpace(out), "ollama")
	}
}

func TestConfigSet_PreservesExistingKeys(t *testing.T) {
	withTestHome(t)
	if _, err := runConfigCmd(t, "set", "llm", "ollama"); err != nil {
		t.Fatalf("first set: %v", err)
	}
	if _, err := runConfigCmd(t, "set", "min-significance", "headline"); err != nil {
		t.Fatalf("second set: %v", err)
	}
	out1, _ := runConfigCmd(t, "get", "llm")
	out2, _ := runConfigCmd(t, "get", "min-significance")
	if strings.TrimSpace(out1) != "ollama" {
		t.Errorf("llm = %q, want ollama (should survive second set)", strings.TrimSpace(out1))
	}
	if strings.TrimSpace(out2) != "headline" {
		t.Errorf("min-significance = %q, want headline", strings.TrimSpace(out2))
	}
}

func TestConfigGet_UnsetKey(t *testing.T) {
	withTestHome(t)
	out, err := runConfigCmd(t, "get", "llm")
	if err != nil {
		t.Fatalf("config get: %v", err)
	}
	if !strings.Contains(out, "not set") {
		t.Errorf("expected 'not set' message, got %q", out)
	}
}

func TestConfigSet_OverwritesPreviousValue(t *testing.T) {
	withTestHome(t)
	runConfigCmd(t, "set", "llm", "ollama")
	runConfigCmd(t, "set", "llm", "openai")
	out, _ := runConfigCmd(t, "get", "llm")
	if strings.TrimSpace(out) != "openai" {
		t.Errorf("got %q, want openai (last set should win)", strings.TrimSpace(out))
	}
}
