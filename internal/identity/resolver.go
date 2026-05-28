// Package identity resolves which commits belong to the user. v0.1 only
// auto-detects user.email from git's own config precedence (repo-local
// .git/config beats global ~/.gitconfig). Manual aliases, GitHub no-reply
// address resolution, and the ~/.gitbrag/identity.yaml store land in feat-015.
package identity

import (
	"errors"
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
)

// ErrNoEmail is returned when neither the repo-local nor the global git
// config defines a user.email. It's exported so callers can suggest the
// `git config --global user.email <email>` fix.
var ErrNoEmail = errors.New("no user.email found in repo-local or ~/.gitconfig")

// ForRepo returns the effective user.email for a repository, mirroring git's
// own precedence: repo-local .git/config wins over global ~/.gitconfig.
func ForRepo(repoPath string) (string, error) {
	repo, err := git.PlainOpen(repoPath)
	if err != nil {
		return "", fmt.Errorf("open repo %s: %w", repoPath, err)
	}
	local, err := repo.Config()
	if err != nil {
		return "", fmt.Errorf("read local config for %s: %w", repoPath, err)
	}
	if email := local.User.Email; email != "" {
		return email, nil
	}

	global, err := config.LoadConfig(config.GlobalScope)
	if err != nil {
		return "", fmt.Errorf("read global git config: %w", err)
	}
	if email := global.User.Email; email != "" {
		return email, nil
	}
	return "", ErrNoEmail
}
