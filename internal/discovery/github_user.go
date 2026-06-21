package discovery

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/go-git/go-git/v5"
	githttp "github.com/go-git/go-git/v5/plumbing/transport/http"
	"github.com/google/go-github/v66/github"
)

// GitHubUserOptions configures FromGitHubUser.
type GitHubUserOptions struct {
	IncludeForks bool   // include forked repositories (default: excluded — usually not original work)
	MaxRepos     int    // cap on repos to clone; 0 = no cap
	BaseURL      string // GitHub API base URL override; tests only
}

// FromGitHubUser discovers handle's public GitHub repositories and clones
// each into a fresh temp directory, returning the local clone paths, the
// resolved github.User (used downstream to build the matching identity —
// see internal/identity.ForGitHubUser), and a cleanup function the caller
// must invoke (typically via defer) to remove the clones.
//
// v1 scope: public repos only — Repositories.ListByUser is the public-repo
// endpoint. Private repos already work today via the path-based command
// against a local clone.
//
// A repo that fails to clone (huge, empty, network blip) is skipped rather
// than failing the whole run — one broken repo shouldn't block analyzing
// the rest of a user's footprint.
func FromGitHubUser(ctx context.Context, handle, token string, opts GitHubUserOptions) (paths []string, ghUser *github.User, cleanup func(), err error) {
	if handle == "" {
		return nil, nil, nil, fmt.Errorf("github user mode: handle must not be empty")
	}
	if token == "" {
		return nil, nil, nil, fmt.Errorf("github user mode needs a token: set GITHUB_TOKEN or pass --token")
	}

	client := github.NewClient(nil).WithAuthToken(token)
	if opts.BaseURL != "" {
		u, perr := url.Parse(strings.TrimRight(opts.BaseURL, "/") + "/")
		if perr != nil {
			return nil, nil, nil, fmt.Errorf("parse base url: %w", perr)
		}
		client.BaseURL = u
		client.UploadURL = u
	}

	user, _, err := client.Users.Get(ctx, handle)
	if err != nil {
		return nil, nil, nil, fmt.Errorf("look up github user %q: %w", handle, err)
	}

	repos, err := listUserRepos(ctx, client, handle, opts)
	if err != nil {
		return nil, nil, nil, err
	}
	if len(repos) == 0 {
		return nil, user, func() {}, nil
	}

	root, err := os.MkdirTemp("", "gitbrag-user-*")
	if err != nil {
		return nil, nil, nil, fmt.Errorf("create temp clone dir: %w", err)
	}
	cleanup = func() { os.RemoveAll(root) }

	var cloned []string
	for _, r := range repos {
		if cerr := ctx.Err(); cerr != nil {
			cleanup()
			return nil, nil, nil, cerr
		}
		dest := filepath.Join(root, r.GetName())
		_, cloneErr := git.PlainCloneContext(ctx, dest, false, &git.CloneOptions{
			URL:  r.GetCloneURL(),
			Auth: &githttp.BasicAuth{Username: "x-access-token", Password: token},
		})
		if cloneErr != nil {
			continue
		}
		cloned = append(cloned, dest)
	}
	return cloned, user, cleanup, nil
}

func listUserRepos(ctx context.Context, client *github.Client, handle string, opts GitHubUserOptions) ([]*github.Repository, error) {
	var all []*github.Repository
	listOpts := &github.RepositoryListByUserOptions{
		Type:        "owner",
		Sort:        "pushed",
		ListOptions: github.ListOptions{PerPage: 50},
	}
	for {
		page, resp, err := client.Repositories.ListByUser(ctx, handle, listOpts)
		if err != nil {
			return nil, fmt.Errorf("list repos for %q: %w", handle, err)
		}
		for _, r := range page {
			if r.GetFork() && !opts.IncludeForks {
				continue
			}
			all = append(all, r)
			if opts.MaxRepos > 0 && len(all) >= opts.MaxRepos {
				return all, nil
			}
		}
		if resp == nil || resp.NextPage == 0 {
			break
		}
		listOpts.Page = resp.NextPage
	}
	return all, nil
}
