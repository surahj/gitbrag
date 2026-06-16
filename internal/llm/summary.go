package llm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"text/template"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

var summaryPromptTmpl = template.Must(
	template.New("summary.tmpl").Parse(mustReadTemplate("templates/summary.tmpl")),
)

// SummarySchema is the JSON schema for the overall-summary LLM call. It asks
// for a single "summary" string field; paragraphs are separated by \n\n.
func SummarySchema() []byte {
	b, err := templatesFS.ReadFile("templates/schema_summary.json")
	if err != nil {
		panic(fmt.Errorf("llm: embed read summary schema: %w", err))
	}
	return b
}

type summaryEnvelope struct {
	Summary string `json:"summary"`
}

// DecodeSummary parses the JSON envelope returned for the summary prompt.
func DecodeSummary(raw string) (string, error) {
	var env summaryEnvelope
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &env); err != nil {
		return "", fmt.Errorf("decode summary response: %w", err)
	}
	return strings.TrimSpace(env.Summary), nil
}

type summaryPromptData struct {
	StartDate    string
	EndDate      string
	RepoCount    int
	TotalThemes  int
	TotalCommits int
	Repos        []summaryRepo
}

type summaryRepo struct {
	Repo        string
	CommitCount int
	ThemeCount  int
	Themes      []summaryTheme
	bestRank    int // highest significance rank among this repo's themes (for ordering)
}

type summaryTheme struct {
	Title        string
	ResumeBullet string
	rank         int // significance rank, for headline-first ordering
}

// BuildSummaryPrompt assembles the prompt for the overall-summary call from
// the already-extracted per-repo accomplishments. The input is intentionally
// compact: repo name, commit count, and one line per theme (title + the
// engineer-facing resume bullet). The summarizer's job is voice + compression,
// not re-derivation.
//
// The summary is a highlight reel: regardless of the report's --include-routine
// flag, it draws only from headline+notable themes, and orders work so the
// most significant accomplishment leads (so the model opens with it). If every
// theme is routine, it falls back to all of them so the summary isn't empty.
func BuildSummaryPrompt(accs []model.Accomplishment) (string, error) {
	if len(accs) == 0 {
		return "", errors.New("BuildSummaryPrompt: no accomplishments to summarize")
	}

	// Highlight-reel floor: notable and above. Fall back to everything if that
	// leaves nothing (a run that was entirely routine work).
	considered := make([]model.Accomplishment, 0, len(accs))
	for _, a := range accs {
		if significanceRank(a.Significance) >= significanceRank(SigNotable) {
			considered = append(considered, a)
		}
	}
	if len(considered) == 0 {
		considered = accs
	}

	byRepo := map[string]*summaryRepo{}
	totalCommits := 0
	commitsCounted := map[string]struct{}{}
	var earliest, latest time.Time

	for _, a := range considered {
		name := repoLabel(a.Cluster)
		r, ok := byRepo[name]
		if !ok {
			r = &summaryRepo{Repo: name, CommitCount: len(a.Cluster.Contributions)}
			byRepo[name] = r
		}
		r.ThemeCount++
		rank := significanceRank(a.Significance)
		if rank > r.bestRank {
			r.bestRank = rank
		}
		r.Themes = append(r.Themes, summaryTheme{
			Title:        strings.TrimSpace(a.Title),
			ResumeBullet: strings.TrimSpace(a.ResumeBullet),
			rank:         rank,
		})

		// Aggregate stats — count contributions once per cluster (since the
		// same Cluster is shared by every theme from that repo).
		if _, seen := commitsCounted[name]; !seen {
			totalCommits += len(a.Cluster.Contributions)
			commitsCounted[name] = struct{}{}
		}
		if earliest.IsZero() || a.Cluster.StartDate.Before(earliest) {
			earliest = a.Cluster.StartDate
		}
		if latest.IsZero() || a.Cluster.EndDate.After(latest) {
			latest = a.Cluster.EndDate
		}
	}

	repos := make([]summaryRepo, 0, len(byRepo))
	for _, r := range byRepo {
		// Order each repo's themes headline-first so the lead line is the
		// biggest thing in that repo.
		sort.SliceStable(r.Themes, func(i, j int) bool {
			return r.Themes[i].rank > r.Themes[j].rank
		})
		repos = append(repos, *r)
	}
	// Repos with a headline lead first; then by commit volume; then name.
	sort.Slice(repos, func(i, j int) bool {
		if repos[i].bestRank != repos[j].bestRank {
			return repos[i].bestRank > repos[j].bestRank
		}
		if repos[i].CommitCount != repos[j].CommitCount {
			return repos[i].CommitCount > repos[j].CommitCount
		}
		return repos[i].Repo < repos[j].Repo
	})

	data := summaryPromptData{
		StartDate:    earliest.Format("2006-01-02"),
		EndDate:      latest.Format("2006-01-02"),
		RepoCount:    len(repos),
		TotalThemes:  len(considered),
		TotalCommits: totalCommits,
		Repos:        repos,
	}

	var buf bytes.Buffer
	if err := summaryPromptTmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("BuildSummaryPrompt: render: %w", err)
	}
	return buf.String(), nil
}

// repoLabel picks a stable display name for a Cluster. Single-repo clusters
// use the repo basename; multi-repo clusters are joined with '+'.
func repoLabel(c model.Cluster) string {
	if len(c.Repos) == 0 {
		return strings.TrimSpace(c.Name)
	}
	names := make([]string, len(c.Repos))
	for i, r := range c.Repos {
		names[i] = filepath.Base(r)
	}
	sort.Strings(names)
	return strings.Join(names, "+")
}
