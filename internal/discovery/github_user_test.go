package discovery

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
)

// localRepo creates a real git repo with one commit at t.TempDir() and
// returns its path — usable directly as a go-git CloneOptions.URL (go-git
// clones plain local filesystem paths without a URL scheme).
func localRepo(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	wt, err := repo.Worktree()
	if err != nil {
		t.Fatalf("Worktree: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte("hello"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := wt.Add("README.md"); err != nil {
		t.Fatal(err)
	}
	_, err = wt.Commit("initial commit", &git.CommitOptions{
		Author: &object.Signature{Name: "Test", Email: "test@example.com"},
	})
	if err != nil {
		t.Fatalf("Commit: %v", err)
	}
	return dir
}

// fakeRepo builds a minimal repos-list JSON entry. cloneURL points at a
// real local repo (see localRepo) so PlainCloneContext actually succeeds.
func fakeRepo(name, cloneURL string, fork bool) map[string]any {
	return map[string]any{
		"id":        1,
		"name":      name,
		"full_name": "octocat/" + name,
		"clone_url": cloneURL,
		"fork":      fork,
	}
}

// newFakeGitHubUserAPI serves GET /users/{handle} and GET /users/{handle}/repos.
func newFakeGitHubUserAPI(t *testing.T, handle string, userID int64, repos []map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		path := strings.Trim(r.URL.Path, "/")
		switch {
		case path == "users/"+handle:
			json.NewEncoder(w).Encode(map[string]any{
				"id":    userID,
				"login": handle,
			})
		case path == "users/"+handle+"/repos":
			json.NewEncoder(w).Encode(repos)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestFromGitHubUser_ClonesNonForkRepos(t *testing.T) {
	src := localRepo(t, "real-repo")
	repos := []map[string]any{
		fakeRepo("real-repo", src, false),
	}
	srv := newFakeGitHubUserAPI(t, "octocat", 12345, repos)

	paths, user, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("FromGitHubUser: %v", err)
	}
	defer cleanup()

	if len(paths) != 1 {
		t.Fatalf("expected 1 cloned repo, got %d: %v", len(paths), paths)
	}
	if _, err := os.Stat(filepath.Join(paths[0], ".git")); err != nil {
		t.Errorf("expected a real clone at %s: %v", paths[0], err)
	}
	if user.GetID() != 12345 || user.GetLogin() != "octocat" {
		t.Errorf("unexpected user: id=%d login=%s", user.GetID(), user.GetLogin())
	}
}

func TestFromGitHubUser_ExcludesForksByDefault(t *testing.T) {
	src := localRepo(t, "forked-repo")
	repos := []map[string]any{
		fakeRepo("forked-repo", src, true),
	}
	srv := newFakeGitHubUserAPI(t, "octocat", 1, repos)

	paths, _, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("FromGitHubUser: %v", err)
	}
	defer cleanup()
	if len(paths) != 0 {
		t.Errorf("expected forks excluded by default, got %d repos", len(paths))
	}
}

func TestFromGitHubUser_IncludeForksOptIn(t *testing.T) {
	src := localRepo(t, "forked-repo")
	repos := []map[string]any{
		fakeRepo("forked-repo", src, true),
	}
	srv := newFakeGitHubUserAPI(t, "octocat", 1, repos)

	paths, _, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL:      srv.URL,
		IncludeForks: true,
	})
	if err != nil {
		t.Fatalf("FromGitHubUser: %v", err)
	}
	defer cleanup()
	if len(paths) != 1 {
		t.Errorf("expected fork included with --include-forks, got %d repos", len(paths))
	}
}

func TestFromGitHubUser_MaxReposCap(t *testing.T) {
	srcA := localRepo(t, "repo-a")
	srcB := localRepo(t, "repo-b")
	repos := []map[string]any{
		fakeRepo("repo-a", srcA, false),
		fakeRepo("repo-b", srcB, false),
	}
	srv := newFakeGitHubUserAPI(t, "octocat", 1, repos)

	paths, _, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL:  srv.URL,
		MaxRepos: 1,
	})
	if err != nil {
		t.Fatalf("FromGitHubUser: %v", err)
	}
	defer cleanup()
	if len(paths) != 1 {
		t.Errorf("expected MaxRepos=1 to cap at 1 repo, got %d", len(paths))
	}
}

func TestFromGitHubUser_NoTokenErrors(t *testing.T) {
	_, _, _, err := FromGitHubUser(context.Background(), "octocat", "", GitHubUserOptions{})
	if err == nil {
		t.Fatal("expected error for missing token")
	}
}

func TestFromGitHubUser_EmptyHandleErrors(t *testing.T) {
	_, _, _, err := FromGitHubUser(context.Background(), "", "tok", GitHubUserOptions{})
	if err == nil {
		t.Fatal("expected error for empty handle")
	}
}

func TestFromGitHubUser_NoReposReturnsEmptyNotError(t *testing.T) {
	srv := newFakeGitHubUserAPI(t, "octocat", 1, []map[string]any{})

	paths, user, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("FromGitHubUser: %v", err)
	}
	defer cleanup()
	if len(paths) != 0 {
		t.Errorf("expected no repos, got %v", paths)
	}
	if user == nil {
		t.Error("expected user to still be resolved even with zero repos")
	}
}

func TestFromGitHubUser_BrokenCloneURLSkippedNotFatal(t *testing.T) {
	repos := []map[string]any{
		fakeRepo("broken-repo", "/nonexistent/path/that/does/not/exist.git", false),
	}
	srv := newFakeGitHubUserAPI(t, "octocat", 1, repos)

	paths, _, cleanup, err := FromGitHubUser(context.Background(), "octocat", "tok", GitHubUserOptions{
		BaseURL: srv.URL,
	})
	if err != nil {
		t.Fatalf("expected broken clone to be skipped, not fatal: %v", err)
	}
	defer cleanup()
	if len(paths) != 0 {
		t.Errorf("expected broken repo to be skipped, got %v", paths)
	}
}
