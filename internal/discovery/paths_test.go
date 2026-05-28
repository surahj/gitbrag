package discovery

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
)

// initRepo creates a real (non-bare) git repo at t.TempDir() and returns its path.
func initRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	return dir
}

func TestFromPaths_HappyPath(t *testing.T) {
	a := initRepo(t)
	b := initRepo(t)

	got, err := FromPaths([]string{a, b})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Errorf("got %v, want [%s %s]", got, a, b)
	}
}

func TestFromPaths_ResolvesRelativeToAbsolute(t *testing.T) {
	repo := initRepo(t)
	t.Chdir(filepath.Dir(repo))

	got, err := FromPaths([]string{"./" + filepath.Base(repo)})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || !filepath.IsAbs(got[0]) {
		t.Errorf("expected one absolute path, got %v", got)
	}
}

func TestFromPaths_Deduplicates(t *testing.T) {
	repo := initRepo(t)
	got, err := FromPaths([]string{repo, repo, repo})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected 1 deduped path, got %d (%v)", len(got), got)
	}
}

func TestFromPaths_NonExistentPath(t *testing.T) {
	_, err := FromPaths([]string{"/this/path/should/not/exist/gitbrag-test"})
	if err == nil {
		t.Fatal("expected error for non-existent path")
	}
}

func TestFromPaths_NotAGitRepo(t *testing.T) {
	dir := t.TempDir() // exists, but no .git/
	_, err := FromPaths([]string{dir})
	if err == nil {
		t.Fatal("expected error for non-git directory")
	}
}

func TestFromPaths_AggregatesErrors(t *testing.T) {
	good := initRepo(t)
	bad1 := "/nope/one"
	bad2 := "/nope/two"
	_, err := FromPaths([]string{good, bad1, bad2})
	if err == nil {
		t.Fatal("expected aggregated error")
	}
	msg := err.Error()
	if !strings.Contains(msg, bad1) || !strings.Contains(msg, bad2) {
		t.Errorf("aggregated error missing one of the bad paths: %s", msg)
	}
}

func TestFromPaths_EmptyInput(t *testing.T) {
	_, err := FromPaths(nil)
	if err == nil {
		t.Fatal("expected error for empty input")
	}
}
