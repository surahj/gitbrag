package extraction

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// fixture builds a real repo at t.TempDir() and exposes a Commit helper.
type fixture struct {
	t    *testing.T
	dir  string
	repo *git.Repository
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	return &fixture{t: t, dir: dir, repo: repo}
}

// Commit writes `content` to `file`, adds it, and commits with the given
// author identity and message. Returns the commit hash.
func (f *fixture) Commit(file, content, msg, authorName, authorEmail string, when time.Time) plumbing.Hash {
	f.t.Helper()
	path := filepath.Join(f.dir, file)
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		f.t.Fatalf("write %s: %v", file, err)
	}
	wt, err := f.repo.Worktree()
	if err != nil {
		f.t.Fatal(err)
	}
	if _, err := wt.Add(file); err != nil {
		f.t.Fatalf("add %s: %v", file, err)
	}
	sig := &object.Signature{Name: authorName, Email: authorEmail, When: when}
	hash, err := wt.Commit(msg, &git.CommitOptions{Author: sig, Committer: sig})
	if err != nil {
		f.t.Fatalf("commit: %v", err)
	}
	return hash
}

func TestExtract_FiltersByAuthor(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	f.Commit("a.txt", "a", "alice 1", "Alice", "alice@example.com", t0)
	f.Commit("b.txt", "b", "bob 1", "Bob", "bob@example.com", t0.Add(time.Hour))
	f.Commit("c.txt", "c", "alice 2", "Alice", "alice@example.com", t0.Add(2*time.Hour))

	alice, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatalf("Extract alice: %v", err)
	}
	if len(alice) != 2 {
		t.Errorf("alice commits: got %d, want 2", len(alice))
	}

	bob, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"bob@example.com"}})
	if err != nil {
		t.Fatalf("Extract bob: %v", err)
	}
	if len(bob) != 1 {
		t.Errorf("bob commits: got %d, want 1", len(bob))
	}

	none, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"charlie@example.com"}})
	if err != nil {
		t.Fatalf("Extract charlie: %v", err)
	}
	if len(none) != 0 {
		t.Errorf("charlie commits: got %d, want 0", len(none))
	}
}

func TestExtract_EmailMatchIsCaseInsensitive(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	f.Commit("a.txt", "a", "msg", "Alice", "Alice@Example.COM", t0)

	got, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d commits, want 1", len(got))
	}
}

func TestExtract_SinceUntilWindow(t *testing.T) {
	f := newFixture(t)
	tJan := time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC)
	tMar := time.Date(2025, 3, 15, 0, 0, 0, 0, time.UTC)
	tJun := time.Date(2025, 6, 15, 0, 0, 0, 0, time.UTC)
	f.Commit("a.txt", "a", "jan", "Alice", "alice@example.com", tJan)
	f.Commit("b.txt", "b", "mar", "Alice", "alice@example.com", tMar)
	f.Commit("c.txt", "c", "jun", "Alice", "alice@example.com", tJun)

	got, err := Extract(context.Background(), Options{
		RepoPath: f.dir,
		Emails:   []string{"alice@example.com"},
		Since:    time.Date(2025, 2, 1, 0, 0, 0, 0, time.UTC),
		Until:    time.Date(2025, 5, 1, 0, 0, 0, 0, time.UTC),
	})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(got) != 1 || got[0].Message != "mar" {
		msgs := make([]string, len(got))
		for i, c := range got {
			msgs[i] = c.Message
		}
		t.Errorf("expected only March commit, got %v", msgs)
	}
}

func TestExtract_CapturesFilesAndStats(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	f.Commit("a.txt", "line1\nline2\nline3\n", "three lines", "Alice", "alice@example.com", t0)

	got, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d commits, want 1", len(got))
	}
	c := got[0]
	if len(c.FilesChanged) != 1 || c.FilesChanged[0] != "a.txt" {
		t.Errorf("FilesChanged = %v, want [a.txt]", c.FilesChanged)
	}
	if c.LinesAdded != 3 {
		t.Errorf("LinesAdded = %d, want 3", c.LinesAdded)
	}
	if c.LinesRemoved != 0 {
		t.Errorf("LinesRemoved = %d, want 0", c.LinesRemoved)
	}
}

func TestExtract_CoAuthorsParsed(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	msg := "Implement thing\n\nCo-authored-by: Bob <bob@example.com>\nCo-authored-by: Carol <carol@example.com>\nCo-authored-by: Bob <BOB@EXAMPLE.COM>\n"
	f.Commit("a.txt", "a", msg, "Alice", "alice@example.com", t0)

	got, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("got %d commits, want 1", len(got))
	}
	co := got[0].CoAuthors
	sort.Strings(co)
	want := []string{"bob@example.com", "carol@example.com"}
	if len(co) != 2 || co[0] != want[0] || co[1] != want[1] {
		t.Errorf("CoAuthors = %v, want %v (dedup case-insensitive)", co, want)
	}
}

func TestExtract_PopulatesSHAAndDateAndMessage(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	hash := f.Commit("a.txt", "a", "full body\n\nmore lines", "Alice", "alice@example.com", t0)

	got, err := Extract(context.Background(), Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if got[0].SHA != hash.String() {
		t.Errorf("SHA = %s, want %s", got[0].SHA, hash.String())
	}
	if !got[0].Date.Equal(t0) {
		t.Errorf("Date = %v, want %v", got[0].Date, t0)
	}
	if got[0].Message != "full body\n\nmore lines" {
		t.Errorf("Message = %q, want full body preserved", got[0].Message)
	}
	if got[0].Repo != f.dir {
		t.Errorf("Repo = %q, want %q", got[0].Repo, f.dir)
	}
}

func TestExtract_ContextCancellation(t *testing.T) {
	f := newFixture(t)
	t0 := time.Date(2025, 1, 1, 10, 0, 0, 0, time.UTC)
	f.Commit("a.txt", "a", "msg", "Alice", "alice@example.com", t0)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := Extract(ctx, Options{RepoPath: f.dir, Emails: []string{"alice@example.com"}})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("got %v, want context.Canceled", err)
	}
}

func TestExtract_RequiresRepoPath(t *testing.T) {
	_, err := Extract(context.Background(), Options{Emails: []string{"a@b.com"}})
	if err == nil {
		t.Fatal("expected error for empty RepoPath")
	}
}

func TestExtract_RequiresEmails(t *testing.T) {
	f := newFixture(t)
	_, err := Extract(context.Background(), Options{RepoPath: f.dir})
	if err == nil {
		t.Fatal("expected error for empty Emails")
	}
}
