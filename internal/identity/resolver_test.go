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

func TestResolveEmails_OverrideIgnoresAutoDetectAndAliases(t *testing.T) {
	isolateHome(t, "global@example.com")
	AddAlias("alias@example.com")
	repo := initRepo(t, "local@example.com")

	got, err := ResolveEmails(repo, []string{"override@example.com"})
	if err != nil {
		t.Fatalf("ResolveEmails: %v", err)
	}
	if len(got) != 1 || got[0] != "override@example.com" {
		t.Errorf("got %v, want only the override (auto-detect and aliases ignored)", got)
	}
}

func TestResolveEmails_AutoDetectUnionedWithAliases(t *testing.T) {
	isolateHome(t, "")
	AddAlias("alias1@example.com")
	AddAlias("alias2@example.com")
	repo := initRepo(t, "local@example.com")

	got, err := ResolveEmails(repo, nil)
	if err != nil {
		t.Fatalf("ResolveEmails: %v", err)
	}
	want := map[string]bool{"local@example.com": true, "alias1@example.com": true, "alias2@example.com": true}
	if len(got) != len(want) {
		t.Fatalf("got %v, want 3 emails (local + 2 aliases)", got)
	}
	for _, e := range got {
		if !want[e] {
			t.Errorf("unexpected email %q in result", e)
		}
	}
}

func TestResolveEmails_AliasesOnlyWhenNoAutoDetect(t *testing.T) {
	isolateHome(t, "") // no global email
	AddAlias("alias@example.com")
	repo := initRepo(t, "") // no local email either

	got, err := ResolveEmails(repo, nil)
	if err != nil {
		t.Fatalf("ResolveEmails: %v", err)
	}
	if len(got) != 1 || got[0] != "alias@example.com" {
		t.Errorf("got %v, want [alias@example.com]", got)
	}
}

func TestResolveEmails_NoEmailAnywhereReturnsErrNoEmail(t *testing.T) {
	isolateHome(t, "")
	repo := initRepo(t, "")

	_, err := ResolveEmails(repo, nil)
	if !errors.Is(err, ErrNoEmail) {
		t.Fatalf("got %v, want ErrNoEmail", err)
	}
}

func TestForGitHubUser_ConstructsNoReplyAndUnionsAliases(t *testing.T) {
	isolateHome(t, "")
	AddAlias("personal@example.com")

	got, err := ForGitHubUser(12345, "octocat", "", nil)
	if err != nil {
		t.Fatalf("ForGitHubUser: %v", err)
	}
	want := map[string]bool{
		"12345+octocat@users.noreply.github.com": true,
		"personal@example.com":                   true,
	}
	if len(got) != len(want) {
		t.Fatalf("got %v, want 2 emails (no-reply + alias)", got)
	}
	for _, e := range got {
		if !want[e] {
			t.Errorf("unexpected email %q", e)
		}
	}
}

func TestForGitHubUser_IncludesProfileEmail(t *testing.T) {
	isolateHome(t, "")
	got, err := ForGitHubUser(12345, "octocat", "octocat@github.com", nil)
	if err != nil {
		t.Fatalf("ForGitHubUser: %v", err)
	}
	found := false
	for _, e := range got {
		if e == "octocat@github.com" {
			found = true
		}
	}
	if !found {
		t.Errorf("expected profile email in result, got %v", got)
	}
}

func TestForGitHubUser_OverrideIgnoresEverythingElse(t *testing.T) {
	isolateHome(t, "")
	AddAlias("alias@example.com")

	got, err := ForGitHubUser(12345, "octocat", "octocat@github.com", []string{"override@example.com"})
	if err != nil {
		t.Fatalf("ForGitHubUser: %v", err)
	}
	if len(got) != 1 || got[0] != "override@example.com" {
		t.Errorf("got %v, want only the override", got)
	}
}

func TestForGitHubUser_NoLoginNoAliasesReturnsErrNoEmail(t *testing.T) {
	isolateHome(t, "")
	_, err := ForGitHubUser(0, "", "", nil)
	if !errors.Is(err, ErrNoEmail) {
		t.Fatalf("got %v, want ErrNoEmail", err)
	}
}

func TestResolveEmails_DedupesAutoDetectAgainstAlias(t *testing.T) {
	isolateHome(t, "")
	AddAlias("Local@Example.com") // same address, different casing, saved as an alias too
	repo := initRepo(t, "local@example.com")

	got, err := ResolveEmails(repo, nil)
	if err != nil {
		t.Fatalf("ResolveEmails: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected case-insensitive dedup to 1 email, got %v", got)
	}
}
