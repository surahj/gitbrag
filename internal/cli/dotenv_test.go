package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadDotEnvFile_MissingFileIsNotAnError(t *testing.T) {
	n, err := loadDotEnvFile(filepath.Join(t.TempDir(), "nonexistent.env"))
	if err != nil {
		t.Fatalf("missing file should not error: %v", err)
	}
	if n != 0 {
		t.Errorf("expected 0 loaded, got %d", n)
	}
}

func TestParseDotEnv_HappyPath(t *testing.T) {
	t.Setenv("GITBRAG_TEST_A", "")
	t.Setenv("GITBRAG_TEST_B", "")
	t.Setenv("GITBRAG_TEST_C", "")
	os.Unsetenv("GITBRAG_TEST_A")
	os.Unsetenv("GITBRAG_TEST_B")
	os.Unsetenv("GITBRAG_TEST_C")

	body := strings.NewReader(`
# a comment
GITBRAG_TEST_A=plain-value

export GITBRAG_TEST_B="quoted value"
GITBRAG_TEST_C='single-quoted'
`)
	n, err := parseDotEnv(body)
	if err != nil {
		t.Fatalf("parseDotEnv: %v", err)
	}
	if n != 3 {
		t.Errorf("expected 3 loaded, got %d", n)
	}
	if os.Getenv("GITBRAG_TEST_A") != "plain-value" {
		t.Errorf("A: got %q", os.Getenv("GITBRAG_TEST_A"))
	}
	if os.Getenv("GITBRAG_TEST_B") != "quoted value" {
		t.Errorf("B: got %q", os.Getenv("GITBRAG_TEST_B"))
	}
	if os.Getenv("GITBRAG_TEST_C") != "single-quoted" {
		t.Errorf("C: got %q", os.Getenv("GITBRAG_TEST_C"))
	}
}

func TestParseDotEnv_PreExistingEnvWins(t *testing.T) {
	t.Setenv("GITBRAG_TEST_PRESET", "from-shell")
	body := strings.NewReader("GITBRAG_TEST_PRESET=from-file\n")
	n, err := parseDotEnv(body)
	if err != nil {
		t.Fatalf("parseDotEnv: %v", err)
	}
	if n != 0 {
		t.Errorf("pre-existing env should not be overwritten, but %d vars loaded", n)
	}
	if os.Getenv("GITBRAG_TEST_PRESET") != "from-shell" {
		t.Errorf("expected shell value to win, got %q", os.Getenv("GITBRAG_TEST_PRESET"))
	}
}

func TestParseDotEnv_RejectsMalformedLine(t *testing.T) {
	body := strings.NewReader("VALID_KEY=ok\nnot a key value pair\n")
	if _, err := parseDotEnv(body); err == nil {
		t.Fatal("expected parse error on malformed line")
	}
}

func TestParseDotEnv_IgnoresCommentsAndBlanks(t *testing.T) {
	os.Unsetenv("GITBRAG_TEST_ONLYONE")
	body := strings.NewReader(`

# leading comment
   # indented comment

GITBRAG_TEST_ONLYONE=here

# trailing
`)
	n, err := parseDotEnv(body)
	if err != nil {
		t.Fatalf("parseDotEnv: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1, got %d", n)
	}
}

func TestLoadDotEnvFile_EndToEnd(t *testing.T) {
	os.Unsetenv("GITBRAG_TEST_E2E")
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	if err := os.WriteFile(path, []byte("GITBRAG_TEST_E2E=loaded\n"), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	n, err := loadDotEnvFile(path)
	if err != nil {
		t.Fatalf("loadDotEnvFile: %v", err)
	}
	if n != 1 {
		t.Errorf("expected 1, got %d", n)
	}
	if os.Getenv("GITBRAG_TEST_E2E") != "loaded" {
		t.Errorf("expected loaded, got %q", os.Getenv("GITBRAG_TEST_E2E"))
	}
}
