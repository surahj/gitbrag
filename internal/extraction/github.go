package extraction

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strings"

	"github.com/go-git/go-git/v5"
	"github.com/google/go-github/v66/github"
	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// GitHubRemote identifies a repo on github.com.
type GitHubRemote struct {
	Owner string
	Repo  string
}

// DetectGitHubRemote inspects a local repo's `origin` remote and returns its
// GitHub owner/repo coordinates. Returns (nil, nil) when origin isn't a
// GitHub URL — callers should treat that as "no enrichment available" rather
// than an error.
func DetectGitHubRemote(repoPath string) (*GitHubRemote, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return nil, fmt.Errorf("open repo %s: %w", repoPath, err)
	}
	remote, err := repo.Remote("origin")
	if err != nil {
		// No origin remote at all → silently no enrichment.
		return nil, nil //nolint:nilnil
	}
	for _, u := range remote.Config().URLs {
		if gh, ok := parseGitHubURL(u); ok {
			return gh, nil
		}
	}
	return nil, nil //nolint:nilnil
}

// parseGitHubURL handles the three remote URL forms that point at github.com:
//
//	https://github.com/owner/repo(.git)?
//	git@github.com:owner/repo(.git)?
//	ssh://git@github.com/owner/repo(.git)?
func parseGitHubURL(raw string) (*GitHubRemote, bool) {
	raw = strings.TrimSpace(raw)

	// SCP-style: git@github.com:owner/repo(.git)?
	if strings.HasPrefix(raw, "git@github.com:") {
		path := strings.TrimPrefix(raw, "git@github.com:")
		return splitOwnerRepo(path)
	}
	// URL-style: https:// or ssh://
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return nil, false
	}
	if !strings.EqualFold(u.Host, "github.com") {
		return nil, false
	}
	return splitOwnerRepo(strings.TrimPrefix(u.Path, "/"))
}

func splitOwnerRepo(path string) (*GitHubRemote, bool) {
	path = strings.TrimSuffix(path, ".git")
	parts := strings.SplitN(path, "/", 3)
	if len(parts) < 2 || parts[0] == "" || parts[1] == "" {
		return nil, false
	}
	return &GitHubRemote{Owner: parts[0], Repo: parts[1]}, true
}

// EnrichWithGitHub attaches PR title + body to each contribution that has an
// associated merged or open PR. Behavior:
//
//   - if the repo has no GitHub remote, returns contribs unchanged (no error)
//   - if token is empty, returns contribs unchanged (no error) — unauthenticated
//     access has a 60/hour rate limit that will torch a real run
//   - per-commit GitHub failures don't kill the run (PRD §6.3)
//
// The httpClient parameter is used only by tests to inject a fake transport;
// production callers should pass nil.
func EnrichWithGitHub(ctx context.Context, repoPath, token string, contribs []model.Contribution, baseURL string) ([]model.Contribution, error) {
	if token == "" {
		return contribs, nil
	}
	gh, err := DetectGitHubRemote(repoPath)
	if err != nil {
		return contribs, fmt.Errorf("detect github remote: %w", err)
	}
	if gh == nil {
		return contribs, nil
	}

	client := github.NewClient(nil).WithAuthToken(token)
	if baseURL != "" {
		u, err := url.Parse(strings.TrimRight(baseURL, "/") + "/")
		if err != nil {
			return contribs, fmt.Errorf("parse base url: %w", err)
		}
		client.BaseURL = u
		client.UploadURL = u
	}

	out := make([]model.Contribution, len(contribs))
	copy(out, contribs)
	for i := range out {
		if err := ctx.Err(); err != nil {
			return out, err
		}
		prs, _, err := client.PullRequests.ListPullRequestsWithCommit(ctx, gh.Owner, gh.Repo, out[i].SHA, nil)
		if err != nil {
			// Soft-fail per-commit: 404 is normal (commit landed without a PR);
			// rate-limit or transport errors shouldn't kill the entire run.
			if isMissing(err) {
				continue
			}
			continue
		}
		if len(prs) == 0 {
			continue
		}
		// Pick the first merged PR; otherwise the first one.
		pr := prs[0]
		for _, candidate := range prs {
			if candidate.GetMerged() {
				pr = candidate
				break
			}
		}
		num := pr.GetNumber()
		out[i].PRNumber = &num
		out[i].PRTitle = pr.GetTitle()
		out[i].PRDescription = pr.GetBody()
	}
	return out, nil
}

func isMissing(err error) bool {
	var ghErr *github.ErrorResponse
	if errors.As(err, &ghErr) {
		return ghErr.Response != nil && ghErr.Response.StatusCode == 404
	}
	return false
}
