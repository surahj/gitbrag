// Package clustering groups accomplishments from different repos whose titles
// describe the same engineering pattern, then exposes helpers to mechanically
// merge a group into one unified Accomplishment (before an LLM re-synthesis
// fills in the narrative and resume bullet).
package clustering

import (
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// simThreshold is the minimum Jaccard similarity (on significant title words)
// to consider two accomplishments from different repos as the same pattern.
// Calibrated against the 2026-06-16 39-repo smoke run:
//   - "Report Generation for Deposits and Withdrawals" (×3) → 1.0 → merge ✓
//   - "Free Spin Queue Setup" (×2)                           → 1.0 → merge ✓
//   - "Transition to gRPC Communication" / "gRPC Communication for Casino Service"
//                                                            → 0.5 → merge ✓
//   - "Account Management API" / "Affiliate Management API"  → 0.0 → no merge ✓
const simThreshold = 0.4

// stopWords are stripped before Jaccard comparison. Only truly generic words
// that add noise without distinguishing meaning (articles, prepositions, and
// overloaded tech nouns that appear in nearly every title).
var stopWords = map[string]bool{
	// articles / prepositions
	"a": true, "an": true, "the": true, "and": true, "or": true,
	"for": true, "to": true, "in": true, "of": true, "on": true,
	"with": true, "by": true, "at": true, "from": true, "into": true,
	"via": true, "up": true, "is": true, "are": true, "was": true, "were": true,
	// generic tech nouns
	"api": true, "service": true, "system": true, "management": true,
	"implementation": true, "enhancement": true, "enhancements": true,
	"development": true, "integration": true, "update": true, "feature": true,
	"support": true, "new": true,
}

// titleWords returns the set of significant (non-stop) words in a title,
// lowercased and stripped of punctuation.
func titleWords(title string) map[string]bool {
	words := make(map[string]bool)
	for _, w := range strings.Fields(strings.ToLower(title)) {
		w = strings.Trim(w, ".,;:!?()[]{}\"'")
		if w != "" && !stopWords[w] {
			words[w] = true
		}
	}
	return words
}

// jaccard returns the Jaccard similarity coefficient for two word sets.
func jaccard(a, b map[string]bool) float64 {
	if len(a) == 0 && len(b) == 0 {
		return 1.0
	}
	if len(a) == 0 || len(b) == 0 {
		return 0.0
	}
	intersection := 0
	for w := range a {
		if b[w] {
			intersection++
		}
	}
	union := len(a) + len(b) - intersection
	return float64(intersection) / float64(union)
}

// repoName returns the base name of the first repo in the accomplishment's cluster.
func repoName(a model.Accomplishment) string {
	if len(a.Cluster.Repos) == 0 {
		return filepath.Base(a.Cluster.Name)
	}
	return filepath.Base(a.Cluster.Repos[0])
}

// GroupAccomplishments groups accomplishments from different repos whose
// titles are semantically similar (Jaccard ≥ simThreshold on significant
// words). Returns a slice of groups in input order; singletons are
// single-element groups. Same-repo accomplishments are never merged.
func GroupAccomplishments(accs []model.Accomplishment) [][]model.Accomplishment {
	n := len(accs)
	if n == 0 {
		return nil
	}

	words := make([]map[string]bool, n)
	for i, a := range accs {
		words[i] = titleWords(a.Title)
	}

	// Union-find with path compression.
	parent := make([]int, n)
	for i := range parent {
		parent[i] = i
	}
	var find func(int) int
	find = func(x int) int {
		if parent[x] != x {
			parent[x] = find(parent[x])
		}
		return parent[x]
	}
	union := func(x, y int) {
		px, py := find(x), find(y)
		if px != py {
			parent[px] = py
		}
	}

	for i := 0; i < n; i++ {
		for j := i + 1; j < n; j++ {
			// Never merge themes from the same repo.
			if repoName(accs[i]) == repoName(accs[j]) {
				continue
			}
			if jaccard(words[i], words[j]) >= simThreshold {
				union(i, j)
			}
		}
	}

	// Collect connected components, preserving input order within each group.
	rootPos := make(map[int]int) // root index → position in groups
	var groups [][]model.Accomplishment
	for i, a := range accs {
		root := find(i)
		pos, ok := rootPos[root]
		if !ok {
			pos = len(groups)
			rootPos[root] = pos
			groups = append(groups, nil)
		}
		groups[pos] = append(groups[pos], a)
	}
	return groups
}

// BuildMergedCluster returns a Cluster that spans all repos in the group.
// StartDate/EndDate are the min/max across all member clusters. Contributions
// are unioned in input order.
func BuildMergedCluster(group []model.Accomplishment) model.Cluster {
	var repos []string
	var allContribs []model.Contribution
	var start, end time.Time
	seen := map[string]bool{}

	for _, a := range group {
		for _, r := range a.Cluster.Repos {
			if !seen[r] {
				seen[r] = true
				repos = append(repos, r)
			}
		}
		allContribs = append(allContribs, a.Cluster.Contributions...)
		if start.IsZero() || a.Cluster.StartDate.Before(start) {
			start = a.Cluster.StartDate
		}
		if end.IsZero() || a.Cluster.EndDate.After(end) {
			end = a.Cluster.EndDate
		}
	}

	names := make([]string, len(repos))
	for i, r := range repos {
		names[i] = filepath.Base(r)
	}
	sort.Strings(names)

	return model.Cluster{
		Name:          strings.Join(names, "+"),
		Repos:         repos,
		StartDate:     start,
		EndDate:       end,
		Contributions: allContribs,
	}
}

// MergeKeyWork returns a deduplicated union of all key-work bullets, in order.
func MergeKeyWork(group []model.Accomplishment) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range group {
		for _, kw := range a.KeyWork {
			if kw = strings.TrimSpace(kw); kw != "" && !seen[kw] {
				seen[kw] = true
				out = append(out, kw)
			}
		}
	}
	return out
}

// MergeFileAreas returns a deduplicated union of all file areas, sorted.
func MergeFileAreas(group []model.Accomplishment) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range group {
		for _, fa := range a.FileAreas {
			if fa = strings.TrimSpace(fa); fa != "" && !seen[fa] {
				seen[fa] = true
				out = append(out, fa)
			}
		}
	}
	sort.Strings(out)
	return out
}

// MergeEvidenceRefs returns a deduplicated union of all evidence SHAs, sorted.
func MergeEvidenceRefs(group []model.Accomplishment) []string {
	seen := map[string]bool{}
	var out []string
	for _, a := range group {
		for _, ref := range a.EvidenceRefs {
			if ref = strings.TrimSpace(ref); ref != "" && !seen[ref] {
				seen[ref] = true
				out = append(out, ref)
			}
		}
	}
	sort.Strings(out)
	return out
}

// AverageConfidence returns the mean confidence across the group.
func AverageConfidence(group []model.Accomplishment) float64 {
	if len(group) == 0 {
		return 0
	}
	sum := 0.0
	for _, a := range group {
		sum += a.Confidence
	}
	return sum / float64(len(group))
}

// MaxSignificance returns the highest significance level across the group.
// Ordering: headline > notable > routine.
func MaxSignificance(group []model.Accomplishment) string {
	best := ""
	bestRank := 0
	for _, a := range group {
		r := sigRank(a.Significance)
		if r > bestRank {
			bestRank = r
			best = a.Significance
		}
	}
	if best == "" {
		return "notable"
	}
	return best
}

func sigRank(s string) int {
	switch s {
	case "headline":
		return 3
	case "notable":
		return 2
	case "routine":
		return 1
	default:
		return 2
	}
}
