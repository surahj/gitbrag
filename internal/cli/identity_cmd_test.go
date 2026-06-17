package cli

import (
	"bytes"
	"strings"
	"testing"
)

func runIdentityCmd(t *testing.T, args ...string) (string, error) {
	t.Helper()
	cmd := newIdentityCmd()
	var buf bytes.Buffer
	cmd.SetOut(&buf)
	cmd.SetErr(&buf)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return buf.String(), err
}

func TestIdentityAdd_ThenList(t *testing.T) {
	withTestHome(t)
	if _, err := runIdentityCmd(t, "add", "work@example.com"); err != nil {
		t.Fatalf("identity add: %v", err)
	}
	out, err := runIdentityCmd(t, "list")
	if err != nil {
		t.Fatalf("identity list: %v", err)
	}
	if !strings.Contains(out, "work@example.com") {
		t.Errorf("expected listed alias, got %q", out)
	}
}

func TestIdentityAdd_NotesGitHubNoReply(t *testing.T) {
	withTestHome(t)
	out, err := runIdentityCmd(t, "add", "12345+octocat@users.noreply.github.com")
	if err != nil {
		t.Fatalf("identity add: %v", err)
	}
	if !strings.Contains(out, "GitHub no-reply") {
		t.Errorf("expected GitHub no-reply note, got %q", out)
	}
}

func TestIdentityList_EmptyShowsHint(t *testing.T) {
	withTestHome(t)
	out, err := runIdentityCmd(t, "list")
	if err != nil {
		t.Fatalf("identity list: %v", err)
	}
	if !strings.Contains(out, "identity add") {
		t.Errorf("expected hint to use `identity add`, got %q", out)
	}
}

func TestIdentityRemove(t *testing.T) {
	withTestHome(t)
	runIdentityCmd(t, "add", "a@example.com")
	runIdentityCmd(t, "add", "b@example.com")
	out, err := runIdentityCmd(t, "remove", "a@example.com")
	if err != nil {
		t.Fatalf("identity remove: %v", err)
	}
	if strings.Contains(out, "a@example.com,") || strings.HasSuffix(strings.TrimSpace(out), "a@example.com") {
		t.Errorf("removed alias should not appear in remaining list: %q", out)
	}
	listOut, _ := runIdentityCmd(t, "list")
	if strings.Contains(listOut, "a@example.com") {
		t.Errorf("removed alias still present in list: %q", listOut)
	}
	if !strings.Contains(listOut, "b@example.com") {
		t.Errorf("unrelated alias should survive removal: %q", listOut)
	}
}
