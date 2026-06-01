package discovery

import (
	"os"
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

// initRepoIn creates a git repo at parent/name (mkdir + PlainInit) and returns the path.
func initRepoIn(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	if _, err := git.PlainInit(dir, false); err != nil {
		t.Fatalf("PlainInit %s: %v", dir, err)
	}
	return dir
}

func TestFromPaths_HappyPath_ExplicitRepos(t *testing.T) {
	a := initRepo(t)
	b := initRepo(t)
	got, err := FromPaths([]string{a, b}, Options{})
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

	got, err := FromPaths([]string{"./" + filepath.Base(repo)}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || !filepath.IsAbs(got[0]) {
		t.Errorf("expected one absolute path, got %v", got)
	}
}

func TestFromPaths_Deduplicates(t *testing.T) {
	repo := initRepo(t)
	got, err := FromPaths([]string{repo, repo, repo}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 {
		t.Errorf("expected 1 deduped path, got %d (%v)", len(got), got)
	}
}

func TestFromPaths_NonExistentPath(t *testing.T) {
	_, err := FromPaths([]string{"/this/path/should/not/exist/gitbrag-test"}, Options{})
	if err == nil {
		t.Fatal("expected error for non-existent path")
	}
}

func TestFromPaths_FileNotDirectory(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "not-a-dir.txt")
	if err := os.WriteFile(file, []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := FromPaths([]string{file}, Options{})
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("expected 'not a directory' error, got: %v", err)
	}
}

func TestFromPaths_EmptyFolderErrors(t *testing.T) {
	dir := t.TempDir() // no .git, no nested repos
	_, err := FromPaths([]string{dir}, Options{})
	if err == nil || !strings.Contains(err.Error(), "no git repos found") {
		t.Fatalf("expected 'no git repos found' error, got: %v", err)
	}
}

func TestFromPaths_AggregatesErrors(t *testing.T) {
	good := initRepo(t)
	bad1 := "/nope/one"
	bad2 := "/nope/two"
	_, err := FromPaths([]string{good, bad1, bad2}, Options{})
	if err == nil {
		t.Fatal("expected aggregated error")
	}
	msg := err.Error()
	if !strings.Contains(msg, bad1) || !strings.Contains(msg, bad2) {
		t.Errorf("aggregated error missing one of the bad paths: %s", msg)
	}
}

func TestFromPaths_EmptyInput(t *testing.T) {
	_, err := FromPaths(nil, Options{})
	if err == nil {
		t.Fatal("expected error for empty input")
	}
}

// --- Folder-scan tests ---

func TestFromPaths_FolderExpandsToNestedRepos(t *testing.T) {
	root := t.TempDir()
	a := initRepoIn(t, root, "api")
	b := initRepoIn(t, root, "web")
	c := initRepoIn(t, root, "worker")

	got, err := FromPaths([]string{root}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d repos, want 3 (%v)", len(got), got)
	}
	wantSet := map[string]bool{a: true, b: true, c: true}
	for _, p := range got {
		if !wantSet[p] {
			t.Errorf("unexpected repo in output: %s", p)
		}
	}
}

func TestFromPaths_FolderRespectsMaxDepth(t *testing.T) {
	root := t.TempDir()
	// repo at depth 1
	near := initRepoIn(t, root, "near")
	// repo at depth 3
	deepParent := filepath.Join(root, "level1", "level2")
	if err := os.MkdirAll(deepParent, 0o755); err != nil {
		t.Fatal(err)
	}
	far := initRepoIn(t, deepParent, "far")

	// Depth 2: should find the near one only.
	got, err := FromPaths([]string{root}, Options{MaxDepth: 2})
	if err != nil {
		t.Fatalf("FromPaths depth=2: %v", err)
	}
	if len(got) != 1 || got[0] != near {
		t.Errorf("depth=2 got %v, want [%s]", got, near)
	}

	// Depth 5: should find both.
	got, err = FromPaths([]string{root}, Options{MaxDepth: 5})
	if err != nil {
		t.Fatalf("FromPaths depth=5: %v", err)
	}
	if len(got) != 2 {
		t.Errorf("depth=5 got %d repos, want 2 (near=%s, far=%s, got=%v)", len(got), near, far, got)
	}
}

func TestFromPaths_FolderSkipsDefaultExcludes(t *testing.T) {
	root := t.TempDir()
	real := initRepoIn(t, root, "my-service")
	// A repo inside node_modules — should be skipped by default.
	_ = initRepoIn(t, root, "node_modules/decoy")
	_ = initRepoIn(t, root, "vendor/decoy2")

	got, err := FromPaths([]string{root}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || got[0] != real {
		t.Errorf("got %v, want [%s] (node_modules/vendor should be skipped)", got, real)
	}
}

func TestFromPaths_FolderSkipsHiddenDirs(t *testing.T) {
	root := t.TempDir()
	real := initRepoIn(t, root, "real-service")
	_ = initRepoIn(t, root, ".cache/decoy")

	got, err := FromPaths([]string{root}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || got[0] != real {
		t.Errorf("got %v, want [%s] (.cache should be skipped)", got, real)
	}
}

func TestFromPaths_FolderDoesNotRecurseIntoRepos(t *testing.T) {
	root := t.TempDir()
	outer := initRepoIn(t, root, "outer")
	// A nested git "repo" inside the outer repo (a submodule-shaped setup).
	// The scanner should report only the outer repo.
	_ = initRepoIn(t, outer, "vendored-submodule")

	got, err := FromPaths([]string{root}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || got[0] != outer {
		t.Errorf("got %v, want [%s] (must not descend into a repo)", got, outer)
	}
}

func TestFromPaths_MixedReposAndFolders(t *testing.T) {
	loneRepo := initRepo(t)

	root := t.TempDir()
	a := initRepoIn(t, root, "api")
	b := initRepoIn(t, root, "web")

	got, err := FromPaths([]string{loneRepo, root}, Options{})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	// loneRepo first (input order), then a and b in lexical order.
	if len(got) != 3 {
		t.Fatalf("got %d repos, want 3 (%v)", len(got), got)
	}
	if got[0] != loneRepo {
		t.Errorf("expected loneRepo first, got %v", got)
	}
	rest := map[string]bool{got[1]: true, got[2]: true}
	if !rest[a] || !rest[b] {
		t.Errorf("expected a and b after loneRepo, got %v (a=%s, b=%s)", got, a, b)
	}
}

func TestFromPaths_CustomExcludes(t *testing.T) {
	root := t.TempDir()
	keep := initRepoIn(t, root, "keep")
	_ = initRepoIn(t, root, "experiments/throwaway")

	got, err := FromPaths([]string{root}, Options{Excludes: []string{"experiments"}})
	if err != nil {
		t.Fatalf("FromPaths: %v", err)
	}
	if len(got) != 1 || got[0] != keep {
		t.Errorf("got %v, want [%s] (custom 'experiments' exclude should apply)", got, keep)
	}
}
