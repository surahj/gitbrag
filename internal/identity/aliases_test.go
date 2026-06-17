package identity

import "testing"

func TestLoadAliases_MissingFileReturnsEmpty(t *testing.T) {
	isolateHome(t, "")
	aliases, err := LoadAliases()
	if err != nil {
		t.Fatalf("LoadAliases: %v", err)
	}
	if len(aliases) != 0 {
		t.Errorf("expected no aliases, got %v", aliases)
	}
}

func TestAddAlias_ThenLoad(t *testing.T) {
	isolateHome(t, "")
	if _, err := AddAlias("work@example.com"); err != nil {
		t.Fatalf("AddAlias: %v", err)
	}
	aliases, err := LoadAliases()
	if err != nil {
		t.Fatalf("LoadAliases: %v", err)
	}
	if len(aliases) != 1 || aliases[0] != "work@example.com" {
		t.Errorf("got %v, want [work@example.com]", aliases)
	}
}

func TestAddAlias_DedupCaseInsensitive(t *testing.T) {
	isolateHome(t, "")
	AddAlias("Work@Example.com")
	aliases, err := AddAlias("work@example.com")
	if err != nil {
		t.Fatalf("AddAlias: %v", err)
	}
	if len(aliases) != 1 {
		t.Errorf("expected dedup to 1 alias, got %v", aliases)
	}
}

func TestAddAlias_EmptyRejected(t *testing.T) {
	isolateHome(t, "")
	if _, err := AddAlias("  "); err == nil {
		t.Fatal("expected error for empty/whitespace email")
	}
}

func TestRemoveAlias(t *testing.T) {
	isolateHome(t, "")
	AddAlias("a@example.com")
	AddAlias("b@example.com")
	aliases, err := RemoveAlias("a@example.com")
	if err != nil {
		t.Fatalf("RemoveAlias: %v", err)
	}
	if len(aliases) != 1 || aliases[0] != "b@example.com" {
		t.Errorf("got %v, want [b@example.com]", aliases)
	}
}

func TestRemoveAlias_CaseInsensitive(t *testing.T) {
	isolateHome(t, "")
	AddAlias("Foo@Example.com")
	aliases, err := RemoveAlias("foo@example.com")
	if err != nil {
		t.Fatalf("RemoveAlias: %v", err)
	}
	if len(aliases) != 0 {
		t.Errorf("expected empty after case-insensitive removal, got %v", aliases)
	}
}

func TestRemoveAlias_NotPresentIsNoop(t *testing.T) {
	isolateHome(t, "")
	AddAlias("a@example.com")
	aliases, err := RemoveAlias("nonexistent@example.com")
	if err != nil {
		t.Fatalf("RemoveAlias: %v", err)
	}
	if len(aliases) != 1 {
		t.Errorf("expected unchanged list, got %v", aliases)
	}
}

func TestIsGitHubNoReply(t *testing.T) {
	cases := map[string]bool{
		"12345+octocat@users.noreply.github.com": true,
		"octocat@users.noreply.github.com":        true,
		"OCTOCAT@USERS.NOREPLY.GITHUB.COM":         true,
		"me@example.com":                          false,
		"@users.noreply.github.com":                false,
		"":                                         false,
	}
	for email, want := range cases {
		if got := IsGitHubNoReply(email); got != want {
			t.Errorf("IsGitHubNoReply(%q) = %v, want %v", email, got, want)
		}
	}
}

func TestDedupeLower(t *testing.T) {
	got := dedupeLower([]string{"A@x.com", "a@x.com", "", "  ", "b@x.com"})
	if len(got) != 2 {
		t.Fatalf("expected 2 deduped entries, got %v", got)
	}
	if got[0] != "A@x.com" {
		t.Errorf("expected first-seen casing preserved, got %q", got[0])
	}
}
