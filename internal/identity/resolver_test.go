package identity

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/go-git/go-git/v5"
)

// initRepo creates a git repo at t.TempDir() with the supplied user.email
// written to its local .git/config. Pass "" to leave it unset.
func initRepo(t *testing.T, localEmail string) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	if localEmail != "" {
		cfg, err := repo.Config()
		if err != nil {
			t.Fatalf("Config: %v", err)
		}
		cfg.User.Email = localEmail
		if err := repo.SetConfig(cfg); err != nil {
			t.Fatalf("SetConfig: %v", err)
		}
	}
	return dir
}

// isolateHome points HOME at a fresh temp dir so the test machine's real
// ~/.gitconfig can't leak in. Optionally writes a global .gitconfig with
// user.email = globalEmail. Returns the HOME dir.
func isolateHome(t *testing.T, globalEmail string) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	// go-git also consults XDG_CONFIG_HOME for ~/.config/git/config — pin it
	// to the same isolated tree so it can't pick up the real one either.
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	if globalEmail != "" {
		path := filepath.Join(home, ".gitconfig")
		content := "[user]\n\temail = " + globalEmail + "\n"
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatalf("write .gitconfig: %v", err)
		}
	}
	return home
}

func TestForRepo_LocalOverride(t *testing.T) {
	isolateHome(t, "global@example.com")
	repo := initRepo(t, "local@example.com")

	got, err := ForRepo(repo)
	if err != nil {
		t.Fatalf("ForRepo: %v", err)
	}
	if got != "local@example.com" {
		t.Errorf("got %q, want local@example.com (local must beat global)", got)
	}
}

func TestForRepo_GlobalFallback(t *testing.T) {
	isolateHome(t, "global@example.com")
	repo := initRepo(t, "")

	got, err := ForRepo(repo)
	if err != nil {
		t.Fatalf("ForRepo: %v", err)
	}
	if got != "global@example.com" {
		t.Errorf("got %q, want global@example.com", got)
	}
}

func TestForRepo_NoEmailAnywhere(t *testing.T) {
	isolateHome(t, "")
	repo := initRepo(t, "")

	_, err := ForRepo(repo)
	if !errors.Is(err, ErrNoEmail) {
		t.Fatalf("got %v, want ErrNoEmail", err)
	}
}

func TestForRepo_NotARepo(t *testing.T) {
	isolateHome(t, "global@example.com")
	dir := t.TempDir() // no .git/

	_, err := ForRepo(dir)
	if err == nil {
		t.Fatal("expected error for non-repo path")
	}
}
