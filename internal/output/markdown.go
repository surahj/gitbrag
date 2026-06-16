// Package output renders Accomplishments into the formats listed in
// PRD §5.6. v0.1 ships Markdown only; json and resume formats land in
// feat-017.
package output

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// MarkdownReport composes a top-level report. Consecutive Accomplishments
// that share the same Cluster repo set are grouped into one section — so
// passing N bullets that all belong to "rewards-service" produces one
// `## rewards-service` heading followed by N `### theme` subsections.
//
// Callers control ordering (typically: repos in the order the user passed
// them on the CLI, then bullets in the order the LLM returned them).
type MarkdownReport struct {
	GeneratedAt     time.Time
	Accomplishments []model.Accomplishment
	// HiddenThemes/HiddenRepos record work filtered out as routine, so the
	// rendered artifact is self-describing when shared or re-read later.
	HiddenThemes int
	HiddenRepos  []string
}

// Render writes the report to w. The shape follows PRD §5.6.1 simplified
// for the v0.1 MVP (one section per repo, no cross-repo clustering).
func (r MarkdownReport) Render(w io.Writer) error {
	if _, err := fmt.Fprintln(w, "# Engineering accomplishments"); err != nil {
		return err
	}
	start, end := r.overallRange()
	if !start.IsZero() {
		fmt.Fprintf(w, "*Generated %s, covering %s to %s*\n\n",
			r.GeneratedAt.Format(dateFmt), start.Format(dateFmt), end.Format(dateFmt))
	} else {
		fmt.Fprintf(w, "*Generated %s*\n\n", r.GeneratedAt.Format(dateFmt))
	}

	// Walk the accomplishments and emit a new section whenever the cluster
	// section key changes. Stable within-repo order is the caller's job.
	for i := 0; i < len(r.Accomplishments); {
		key := sectionKey(r.Accomplishments[i].Cluster)
		j := i + 1
		for j < len(r.Accomplishments) && sectionKey(r.Accomplishments[j].Cluster) == key {
			j++
		}
		if err := renderRepoSection(w, r.Accomplishments[i:j]); err != nil {
			return err
		}
		i = j
	}

	if r.HiddenThemes > 0 {
		fmt.Fprintln(w, "---")
		fmt.Fprintln(w)
		footer := fmt.Sprintf("*%d routine theme%s hidden", r.HiddenThemes, plural(r.HiddenThemes))
		if len(r.HiddenRepos) > 0 {
			footer += fmt.Sprintf(" (%d repo%s dropped entirely: %s)",
				len(r.HiddenRepos), plural(len(r.HiddenRepos)), strings.Join(r.HiddenRepos, ", "))
		}
		footer += ". Regenerate with --include-routine to include them.*"
		fmt.Fprintln(w, footer)
	}
	return nil
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

const dateFmt = "2006-01-02"

func (r MarkdownReport) overallRange() (time.Time, time.Time) {
	var start, end time.Time
	for _, a := range r.Accomplishments {
		if start.IsZero() || a.Cluster.StartDate.Before(start) {
			start = a.Cluster.StartDate
		}
		if end.IsZero() || a.Cluster.EndDate.After(end) {
			end = a.Cluster.EndDate
		}
	}
	return start, end
}

func sectionKey(c model.Cluster) string {
	names := make([]string, len(c.Repos))
	for i, r := range c.Repos {
		names[i] = filepath.Base(r)
	}
	sort.Strings(names)
	return strings.Join(names, "+")
}

func renderRepoSection(w io.Writer, group []model.Accomplishment) error {
	if len(group) == 0 {
		return nil
	}
	cluster := group[0].Cluster

	repoNames := make([]string, len(cluster.Repos))
	for i, r := range cluster.Repos {
		repoNames[i] = filepath.Base(r)
	}
	header := "Untitled"
	switch {
	case len(repoNames) == 1:
		header = repoNames[0]
	case len(repoNames) > 1:
		header = "Cross-repo"
	}

	fmt.Fprintf(w, "## %s (%s, %d commits surveyed)\n\n",
		header, niceRange(cluster.StartDate, cluster.EndDate), len(cluster.Contributions))
	if len(repoNames) > 1 {
		fmt.Fprintf(w, "**Spanned repos:** %s\n\n", strings.Join(repoNames, ", "))
	}

	for i, a := range group {
		if i > 0 {
			fmt.Fprintln(w, "---")
			fmt.Fprintln(w)
		}
		title := strings.TrimSpace(a.Title)
		if title == "" {
			title = "(untitled theme)"
		}
		fmt.Fprintf(w, "### %s\n\n", title)

		if narr := strings.TrimSpace(a.Narrative); narr != "" {
			fmt.Fprintln(w, narr)
			fmt.Fprintln(w)
		}

		if len(a.KeyWork) > 0 {
			fmt.Fprintln(w, "**Key work:**")
			for _, kw := range a.KeyWork {
				kw = strings.TrimSpace(kw)
				if kw == "" {
					continue
				}
				fmt.Fprintf(w, "- %s\n", kw)
			}
			fmt.Fprintln(w)
		}

		if impact := strings.TrimSpace(a.Impact); impact != "" {
			fmt.Fprintf(w, "**Impact:** %s\n\n", impact)
		}

		if len(a.FileAreas) > 0 {
			fmt.Fprintf(w, "**File areas:** %s\n\n", strings.Join(a.FileAreas, ", "))
		}

		if rb := strings.TrimSpace(a.ResumeBullet); rb != "" {
			fmt.Fprintf(w, "**Resume bullet:** %s\n\n", rb)
		}

		fmt.Fprint(w, "**Evidence:** ")
		if len(a.EvidenceRefs) > 0 {
			fmt.Fprint(w, strings.Join(a.EvidenceRefs, ", "))
		} else {
			fmt.Fprint(w, "(none cited)")
		}
		if a.Confidence > 0 {
			fmt.Fprintf(w, " — confidence %.0f%%", a.Confidence*100)
		}
		fmt.Fprintln(w)
		fmt.Fprintln(w)
	}
	return nil
}

func niceRange(s, e time.Time) string {
	if s.Equal(e) || s.Format(dateFmt) == e.Format(dateFmt) {
		return s.Format(dateFmt)
	}
	return s.Format(dateFmt) + " – " + e.Format(dateFmt)
}
