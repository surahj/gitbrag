// Package discovery turns user input into a list of git repositories the
// pipeline will analyze. v0.1 implements explicit-path mode only; scan mode
// (feat-011) and GitHub user mode (feat-012) live next to it.
package discovery

import (
	"errors"
	"fmt"
	"path/filepath"

	"github.com/go-git/go-git/v5"
)

// FromPaths validates each user-supplied path, returning the absolute,
// deduplicated list of repositories to analyze. Per PRD §5.1.1 this is the
// "explicit paths" input mode.
//
// Validation is strict: any path that doesn't exist or isn't a git repository
// produces an error. Errors are aggregated via errors.Join so the user sees
// every problem at once rather than fixing typos one at a time.
func FromPaths(paths []string) ([]string, error) {
	if len(paths) == 0 {
		return nil, errors.New("no repo paths provided")
	}

	seen := make(map[string]struct{}, len(paths))
	out := make([]string, 0, len(paths))
	var errs []error

	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: resolve absolute path: %w", p, err))
			continue
		}
		if _, dup := seen[abs]; dup {
			continue
		}
		if _, err := git.PlainOpen(abs); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", abs, err))
			continue
		}
		seen[abs] = struct{}{}
		out = append(out, abs)
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}
