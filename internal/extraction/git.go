// Package extraction pulls user-authored work out of repositories. git.go
// covers local git via go-git (PRD §5.3.1); github.go (feat-013) layers PR
// and review metadata on top via the GitHub API.
package extraction

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/go-git/go-git/v5"
	"github.com/go-git/go-git/v5/plumbing/object"
	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// Options configures a single Extract call against one repo.
type Options struct {
	RepoPath string
	Emails   []string  // match commits whose author email is any of these (case-insensitive)
	Since    time.Time // zero value = no lower bound
	Until    time.Time // zero value = no upper bound
}

// Extract walks the repo's HEAD history and returns Contributions authored by
// any of opts.Emails within the optional time window. It honors ctx
// cancellation so Ctrl+C aborts a long walk.
//
// Privacy: only metadata is captured — commit message, file paths, and line
// counts. File contents and diff bodies never leave go-git. PRD §5.5.4.
func Extract(ctx context.Context, opts Options) ([]model.Contribution, error) {
	if opts.RepoPath == "" {
		return nil, errors.New("extraction: RepoPath is required")
	}
	if len(opts.Emails) == 0 {
		return nil, errors.New("extraction: at least one author email is required")
	}

	repo, err := git.PlainOpen(opts.RepoPath)
	if err != nil {
		return nil, fmt.Errorf("open repo %s: %w", opts.RepoPath, err)
	}
	iter, err := repo.Log(&git.LogOptions{})
	if err != nil {
		return nil, fmt.Errorf("log %s: %w", opts.RepoPath, err)
	}
	defer iter.Close()

	want := lowerSet(opts.Emails)
	var out []model.Contribution
	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		c, err := iter.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("iterate commits in %s: %w", opts.RepoPath, err)
		}
		if !want[strings.ToLower(c.Author.Email)] {
			continue
		}
		when := c.Author.When
		if !opts.Since.IsZero() && when.Before(opts.Since) {
			continue
		}
		if !opts.Until.IsZero() && when.After(opts.Until) {
			continue
		}

		files, added, removed, err := commitStats(c)
		if err != nil {
			return nil, fmt.Errorf("stats %s @ %s: %w", opts.RepoPath, c.Hash, err)
		}

		out = append(out, model.Contribution{
			Repo:         opts.RepoPath,
			SHA:          c.Hash.String(),
			AuthorEmail:  c.Author.Email,
			Date:         when,
			Message:      c.Message,
			FilesChanged: files,
			LinesAdded:   added,
			LinesRemoved: removed,
			CoAuthors:    parseCoAuthors(c.Message),
		})
	}
	return out, nil
}

func commitStats(c *object.Commit) ([]string, int, int, error) {
	stats, err := c.Stats()
	if err != nil {
		return nil, 0, 0, err
	}
	files := make([]string, 0, len(stats))
	var added, removed int
	for _, s := range stats {
		files = append(files, s.Name)
		added += s.Addition
		removed += s.Deletion
	}
	return files, added, removed, nil
}

// Matches both the standard `Co-authored-by:` trailer (RFC 822-style) and the
// shorter "Co-authored-by: Name <email>" form GitHub generates.
var coAuthorRE = regexp.MustCompile(`(?im)^Co-authored-by:\s*[^<]*<([^>]+)>\s*$`)

func parseCoAuthors(msg string) []string {
	matches := coAuthorRE.FindAllStringSubmatch(msg, -1)
	if len(matches) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(matches))
	var out []string
	for _, m := range matches {
		email := strings.ToLower(strings.TrimSpace(m[1]))
		if email == "" {
			continue
		}
		if _, dup := seen[email]; dup {
			continue
		}
		seen[email] = struct{}{}
		out = append(out, email)
	}
	return out
}

func lowerSet(emails []string) map[string]bool {
	s := make(map[string]bool, len(emails))
	for _, e := range emails {
		s[strings.ToLower(strings.TrimSpace(e))] = true
	}
	return s
}
