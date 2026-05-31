package extraction

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func TestParseGitHubURL(t *testing.T) {
	cases := []struct {
		in        string
		wantOwner string
		wantRepo  string
		wantOK    bool
	}{
		{"https://github.com/foo/bar.git", "foo", "bar", true},
		{"https://github.com/foo/bar", "foo", "bar", true},
		{"git@github.com:foo/bar.git", "foo", "bar", true},
		{"git@github.com:foo/bar", "foo", "bar", true},
		{"ssh://git@github.com/foo/bar.git", "foo", "bar", true},
		{"https://gitlab.com/foo/bar.git", "", "", false},
		{"https://example.com/foo/bar.git", "", "", false},
		{"not a url", "", "", false},
		{"https://github.com/", "", "", false},
		{"git@github.com:foo", "", "", false},
	}
	for _, c := range cases {
		got, ok := parseGitHubURL(c.in)
		if ok != c.wantOK {
			t.Errorf("%q: ok=%v, want %v", c.in, ok, c.wantOK)
			continue
		}
		if !ok {
			continue
		}
		if got.Owner != c.wantOwner || got.Repo != c.wantRepo {
			t.Errorf("%q: got %s/%s, want %s/%s", c.in, got.Owner, got.Repo, c.wantOwner, c.wantRepo)
		}
	}
}

// repoWithOrigin builds a real on-disk repo and configures `origin` to point
// at the supplied URL. Returns the repo path.
func repoWithOrigin(t *testing.T, originURL string) string {
	t.Helper()
	dir := t.TempDir()
	repo, err := git.PlainInit(dir, false)
	if err != nil {
		t.Fatalf("PlainInit: %v", err)
	}
	if originURL != "" {
		if _, err := repo.CreateRemote(&config.RemoteConfig{
			Name: "origin",
			URLs: []string{originURL},
		}); err != nil {
			t.Fatalf("CreateRemote: %v", err)
		}
	}
	return dir
}

func TestDetectGitHubRemote_GitHubOrigin(t *testing.T) {
	dir := repoWithOrigin(t, "git@github.com:acme/widgets.git")
	got, err := DetectGitHubRemote(dir)
	if err != nil {
		t.Fatalf("DetectGitHubRemote: %v", err)
	}
	if got == nil || got.Owner != "acme" || got.Repo != "widgets" {
		t.Errorf("got %+v, want acme/widgets", got)
	}
}

func TestDetectGitHubRemote_NonGitHubOriginReturnsNil(t *testing.T) {
	dir := repoWithOrigin(t, "https://gitlab.com/acme/widgets.git")
	got, err := DetectGitHubRemote(dir)
	if err != nil {
		t.Fatalf("DetectGitHubRemote: %v", err)
	}
	if got != nil {
		t.Errorf("got %+v, want nil (gitlab URL)", got)
	}
}

func TestDetectGitHubRemote_NoOriginReturnsNil(t *testing.T) {
	dir := repoWithOrigin(t, "")
	got, err := DetectGitHubRemote(dir)
	if err != nil {
		t.Fatalf("DetectGitHubRemote: %v", err)
	}
	if got != nil {
		t.Errorf("got %+v, want nil (no remote)", got)
	}
}

// fakeGitHub serves the subset of the API we use.
func newFakeGitHub(t *testing.T, prsBySHA map[string][]map[string]any) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Path is e.g. /repos/foo/bar/commits/{sha}/pulls
		parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
		if len(parts) >= 6 && parts[0] == "repos" && parts[3] == "commits" && parts[5] == "pulls" {
			sha := parts[4]
			w.Header().Set("Content-Type", "application/json")
			prs, ok := prsBySHA[sha]
			if !ok {
				prs = []map[string]any{}
			}
			_ = json.NewEncoder(w).Encode(prs)
			return
		}
		http.NotFound(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestEnrichWithGitHub_NoTokenSkips(t *testing.T) {
	dir := repoWithOrigin(t, "https://github.com/foo/bar.git")
	in := []model.Contribution{{SHA: "abc"}}
	got, err := EnrichWithGitHub(context.Background(), dir, "", in, "")
	if err != nil {
		t.Fatalf("EnrichWithGitHub: %v", err)
	}
	if len(got) != 1 || got[0].PRNumber != nil {
		t.Errorf("expected contribs unchanged with empty token, got %+v", got)
	}
}

func TestEnrichWithGitHub_NoGitHubRemoteSkips(t *testing.T) {
	dir := repoWithOrigin(t, "https://gitlab.com/foo/bar.git")
	in := []model.Contribution{{SHA: "abc"}}
	got, err := EnrichWithGitHub(context.Background(), dir, "tok", in, "")
	if err != nil {
		t.Fatalf("EnrichWithGitHub: %v", err)
	}
	if got[0].PRNumber != nil {
		t.Errorf("non-github repo should not get enriched, got %+v", got[0])
	}
}

func TestEnrichWithGitHub_HappyPath(t *testing.T) {
	dir := repoWithOrigin(t, "https://github.com/foo/bar.git")
	srv := newFakeGitHub(t, map[string][]map[string]any{
		"sha111": {{
			"number":    142,
			"title":     "Add stripe webhook handler",
			"body":      "Implements idempotent dedup keyed on event ID.",
			"merged_at": "2025-10-15T10:00:00Z",
		}},
		"sha222": {{
			"number": 99,
			"title":  "WIP: untouched draft",
			"body":   "",
		}},
		"sha333": {}, // no PR
	})
	in := []model.Contribution{
		{SHA: "sha111", Date: time.Now()},
		{SHA: "sha222", Date: time.Now()},
		{SHA: "sha333", Date: time.Now()},
	}
	got, err := EnrichWithGitHub(context.Background(), dir, "tok", in, srv.URL)
	if err != nil {
		t.Fatalf("EnrichWithGitHub: %v", err)
	}
	if got[0].PRNumber == nil || *got[0].PRNumber != 142 {
		t.Errorf("sha111 PRNumber = %v, want 142", got[0].PRNumber)
	}
	if got[0].PRTitle != "Add stripe webhook handler" {
		t.Errorf("sha111 PRTitle = %q", got[0].PRTitle)
	}
	if !strings.Contains(got[0].PRDescription, "dedup") {
		t.Errorf("sha111 PRDescription not populated: %q", got[0].PRDescription)
	}
	if got[1].PRNumber == nil || *got[1].PRNumber != 99 {
		t.Errorf("sha222 PRNumber = %v, want 99", got[1].PRNumber)
	}
	if got[2].PRNumber != nil {
		t.Errorf("sha333 should have no PR, got %v", got[2].PRNumber)
	}
}

func TestEnrichWithGitHub_ContextCancel(t *testing.T) {
	dir := repoWithOrigin(t, "https://github.com/foo/bar.git")
	srv := newFakeGitHub(t, map[string][]map[string]any{})
	in := []model.Contribution{{SHA: "sha1"}, {SHA: "sha2"}}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := EnrichWithGitHub(ctx, dir, "tok", in, srv.URL)
	if err == nil {
		t.Fatal("expected error on cancelled ctx")
	}
}
