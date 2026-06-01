// Package discovery turns user input into a list of git repositories the
// pipeline will analyze. v0.1 implements smart-path discovery (auto-detects
// whether each input is a repo or a parent folder of repos). GitHub user
// mode lives next to it in feat-012.
package discovery

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/go-git/go-git/v5"
)

// Options controls folder-scan behavior. The zero value uses sensible
// defaults — callers can pass discovery.Options{} when they don't care.
type Options struct {
	// MaxDepth caps how deep folder scans recurse. 0 → defaultMaxDepth.
	// Set to -1 to recurse without limit (use with care on large trees).
	MaxDepth int

	// Excludes adds to the built-in skip list (node_modules, vendor, etc.).
	// Match is on the directory's base name, not full path.
	Excludes []string
}

const defaultMaxDepth = 3

// defaultExcludes are directory names we never recurse into when scanning,
// no matter what the user passes. They produce no repos and lots of noise.
var defaultExcludes = []string{
	"node_modules", "vendor", "dist", "build", "target",
	".venv", ".tox", "__pycache__",
}

// FromPaths resolves a mix of explicit repo paths and parent-of-repos folder
// paths into a flat list of discovered git repositories.
//
// For each input:
//   - if the path contains a `.git/` directory or file, it is treated as a
//     single repo;
//   - otherwise the path is walked up to MaxDepth, and every nested git repo
//     is collected.
//
// Errors aggregate: non-existent paths, files passed as inputs, and folders
// that produce zero repos all contribute to a joined error so the user sees
// every problem at once.
func FromPaths(inputs []string, opts Options) ([]string, error) {
	if len(inputs) == 0 {
		return nil, errors.New("no repo paths provided")
	}

	depth := opts.MaxDepth
	if depth == 0 {
		depth = defaultMaxDepth
	}

	excludes := make(map[string]struct{}, len(defaultExcludes)+len(opts.Excludes))
	for _, e := range defaultExcludes {
		excludes[e] = struct{}{}
	}
	for _, e := range opts.Excludes {
		e = strings.TrimSpace(e)
		if e != "" {
			excludes[e] = struct{}{}
		}
	}

	seen := make(map[string]struct{}, len(inputs))
	out := make([]string, 0, len(inputs))
	var errs []error

	add := func(abs string) {
		if _, dup := seen[abs]; dup {
			return
		}
		seen[abs] = struct{}{}
		out = append(out, abs)
	}

	for _, raw := range inputs {
		abs, err := filepath.Abs(raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: resolve absolute path: %w", raw, err))
			continue
		}
		info, err := os.Stat(abs)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", abs, err))
			continue
		}
		if !info.IsDir() {
			errs = append(errs, fmt.Errorf("%s: not a directory", abs))
			continue
		}

		if isGitRepo(abs) {
			if _, err := git.PlainOpen(abs); err != nil {
				errs = append(errs, fmt.Errorf("%s: %w", abs, err))
				continue
			}
			add(abs)
			continue
		}

		found, err := scanFolder(abs, depth, excludes)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: scan: %w", abs, err))
			continue
		}
		if len(found) == 0 {
			errs = append(errs, fmt.Errorf("%s: no git repos found (scanned %d level%s deep, excluded %s)",
				abs, depth, plural(depth), strings.Join(sortedKeys(excludes), ", ")))
			continue
		}
		for _, p := range found {
			add(p)
		}
	}

	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return out, nil
}

// isGitRepo returns true when path contains a `.git` entry — either the
// usual directory or the small text file used for worktrees / submodules.
func isGitRepo(path string) bool {
	_, err := os.Stat(filepath.Join(path, ".git"))
	return err == nil
}

// scanFolder walks root up to maxDepth, collecting every directory that
// looks like a git repo. Symlinks are NOT followed (filepath.WalkDir's
// default). When a repo is found, its subtree is not traversed.
func scanFolder(root string, maxDepth int, excludes map[string]struct{}) ([]string, error) {
	var found []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			// Skip unreadable subtrees rather than aborting the whole scan.
			if d != nil && d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if !d.IsDir() {
			return nil
		}
		depth := relDepth(root, path)
		if maxDepth >= 0 && depth > maxDepth {
			return fs.SkipDir
		}
		name := d.Name()
		if path != root {
			if _, skip := excludes[name]; skip {
				return fs.SkipDir
			}
			if strings.HasPrefix(name, ".") {
				return fs.SkipDir
			}
		}
		if path != root && isGitRepo(path) {
			found = append(found, path)
			return fs.SkipDir // don't recurse INTO a repo
		}
		return nil
	})
	sort.Strings(found)
	return found, err
}

func relDepth(root, path string) int {
	if path == root {
		return 0
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return 0
	}
	return strings.Count(rel, string(filepath.Separator)) + 1
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

func sortedKeys(m map[string]struct{}) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
