// Package identity resolves which commits belong to the user. ForRepo
// auto-detects a single email from git's own config precedence (repo-local
// .git/config beats global ~/.gitconfig). ResolveEmails (feat-015) widens
// that to the full set of "this is also me" addresses: saved aliases from
// ~/.gitbrag/identity.yaml, plus --author overrides for one-off runs.
package identity

import (
	"errors"
	"fmt"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/config"
)

// ForGitHubUser returns the set of emails that count as identity for a
// GitHub user discovered via `gitbrag user <handle>` (feat-012). The repos
// in that mode are fresh clones with no local git config of their own, so
// ForRepo-style auto-detection doesn't apply — identity instead comes from:
//
//  1. The constructed no-reply commit address GitHub assigns every account
//     ({id}+{login}@users.noreply.github.com), which is what most commits
//     pushed through the GitHub web UI or default git clients carry.
//  2. The account's public profile email, if the user has made one visible.
//  3. Every alias saved via `gitbrag identity add` — covers commits made
//     with a personal/work email that isn't discoverable from the API.
//
// overrides (--author-equivalent), if non-empty, replaces all of the above
// — same true-override semantics as ResolveEmails.
func ForGitHubUser(id int64, login, profileEmail string, overrides []string) ([]string, error) {
	if len(overrides) > 0 {
		return dedupeLower(overrides), nil
	}

	var emails []string
	if login != "" {
		emails = append(emails, fmt.Sprintf("%d+%s@users.noreply.github.com", id, login))
	}
	if profileEmail != "" {
		emails = append(emails, profileEmail)
	}

	aliases, err := LoadAliases()
	if err != nil {
		return nil, err
	}
	emails = append(emails, aliases...)

	emails = dedupeLower(emails)
	if len(emails) == 0 {
		return nil, ErrNoEmail
	}
	return emails, nil
}

// ResolveEmails returns the full set of email addresses extraction should
// match against for repoPath.
//
// If overrides is non-empty (from repeatable --author flags), it is used
// verbatim — a true override, ignoring both git-config auto-detection and
// saved identity aliases. This is for one-off runs (e.g. inspecting a
// colleague's contributions) where mixing in your own identity would be
// wrong.
//
// Otherwise the result is the repo's auto-detected git-config email (if
// any) unioned with every alias saved via `gitbrag identity add` in
// ~/.gitbrag/identity.yaml — the common case of "this is also me" across
// a work email, a personal email, and a GitHub no-reply address.
//
// Returns ErrNoEmail only when overrides is empty AND there is no
// git-config email AND no saved aliases.
func ResolveEmails(repoPath string, overrides []string) ([]string, error) {
	if len(overrides) > 0 {
		return dedupeLower(overrides), nil
	}

	var emails []string
	if email, err := ForRepo(repoPath); err == nil {
		emails = append(emails, email)
	} else if !errors.Is(err, ErrNoEmail) {
		return nil, err
	}

	aliases, err := LoadAliases()
	if err != nil {
		return nil, err
	}
	emails = append(emails, aliases...)

	emails = dedupeLower(emails)
	if len(emails) == 0 {
		return nil, ErrNoEmail
	}
	return emails, nil
}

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
