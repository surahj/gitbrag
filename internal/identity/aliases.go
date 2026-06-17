package identity

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// IdentityPath returns the saved-aliases file: ~/.gitbrag/identity.yaml.
func IdentityPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return filepath.Join(".", ".gitbrag", "identity.yaml")
	}
	return filepath.Join(home, ".gitbrag", "identity.yaml")
}

type identityFile struct {
	Aliases []string `yaml:"aliases"`
}

// LoadAliases reads saved email aliases from ~/.gitbrag/identity.yaml. A
// missing file returns an empty (nil) slice, not an error.
func LoadAliases() ([]string, error) {
	path := IdentityPath()
	b, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("identity: read %s: %w", path, err)
	}
	var f identityFile
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, fmt.Errorf("identity: parse %s: %w", path, err)
	}
	return f.Aliases, nil
}

// SaveAliases writes aliases to ~/.gitbrag/identity.yaml, sorted for stable
// diffs.
func SaveAliases(aliases []string) error {
	sorted := append([]string(nil), aliases...)
	sort.Strings(sorted)

	b, err := yaml.Marshal(identityFile{Aliases: sorted})
	if err != nil {
		return fmt.Errorf("identity: encode: %w", err)
	}
	path := IdentityPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("identity: create %s: %w", filepath.Dir(path), err)
	}
	if err := os.WriteFile(path, b, 0o644); err != nil {
		return fmt.Errorf("identity: write %s: %w", path, err)
	}
	return nil
}

// AddAlias adds email to the saved alias list (case-insensitive dedup) and
// returns the updated, sorted list.
func AddAlias(email string) ([]string, error) {
	email = strings.TrimSpace(email)
	if email == "" {
		return nil, fmt.Errorf("identity: email must not be empty")
	}
	aliases, err := LoadAliases()
	if err != nil {
		return nil, err
	}
	if !containsFold(aliases, email) {
		aliases = append(aliases, email)
	}
	if err := SaveAliases(aliases); err != nil {
		return nil, err
	}
	sort.Strings(aliases)
	return aliases, nil
}

// RemoveAlias removes email from the saved alias list (case-insensitive)
// and returns the updated, sorted list.
func RemoveAlias(email string) ([]string, error) {
	aliases, err := LoadAliases()
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(aliases))
	for _, a := range aliases {
		if !strings.EqualFold(a, email) {
			out = append(out, a)
		}
	}
	if err := SaveAliases(out); err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

func containsFold(list []string, s string) bool {
	for _, item := range list {
		if strings.EqualFold(item, s) {
			return true
		}
	}
	return false
}

// githubNoReplyRe matches GitHub's commit-email no-reply formats:
//   - {id}+{username}@users.noreply.github.com
//   - {username}@users.noreply.github.com
var githubNoReplyRe = regexp.MustCompile(`(?i)^([0-9]+\+)?[a-z0-9][a-z0-9-]*@users\.noreply\.github\.com$`)

// IsGitHubNoReply reports whether email matches GitHub's no-reply commit
// email format. Surfaced by `gitbrag identity add` so the user gets
// confirmation their GitHub-flavored address was recognized.
func IsGitHubNoReply(email string) bool {
	return githubNoReplyRe.MatchString(strings.TrimSpace(email))
}

// dedupeLower deduplicates emails case-insensitively, preserving first-seen
// casing and order. Empty entries (after trimming) are dropped.
func dedupeLower(emails []string) []string {
	seen := make(map[string]bool, len(emails))
	out := make([]string, 0, len(emails))
	for _, e := range emails {
		e = strings.TrimSpace(e)
		if e == "" {
			continue
		}
		key := strings.ToLower(e)
		if !seen[key] {
			seen[key] = true
			out = append(out, e)
		}
	}
	return out
}
