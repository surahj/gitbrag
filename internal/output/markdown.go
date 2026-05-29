// Package output renders Accomplishments into the formats listed in
// PRD §5.6. v0.1 ships Markdown only; json and resume formats land in
// feat-017.
package output

import (
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// MarkdownReport composes a top-level report. Accomplishments are rendered
// in the order supplied — callers control sequencing (typically: repos in
// the order the user passed them on the CLI).
type MarkdownReport struct {
	GeneratedAt     time.Time
	Accomplishments []model.Accomplishment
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

	for _, a := range r.Accomplishments {
		if err := renderAccomplishment(w, a); err != nil {
			return err
		}
	}
	return nil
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

func renderAccomplishment(w io.Writer, a model.Accomplishment) error {
	repoNames := make([]string, len(a.Cluster.Repos))
	for i, r := range a.Cluster.Repos {
		repoNames[i] = filepath.Base(r)
	}
	sectionHeader := "Untitled"
	if len(repoNames) == 1 {
		sectionHeader = repoNames[0]
	} else if len(repoNames) > 1 {
		sectionHeader = "Cross-repo"
	}

	fmt.Fprintf(w, "## %s (%s)\n", sectionHeader, niceRange(a.Cluster.StartDate, a.Cluster.EndDate))

	title := strings.TrimSpace(a.Title)
	if title == "" {
		title = "(untitled accomplishment)"
	}
	fmt.Fprintf(w, "### %s\n\n", title)

	if bullet := strings.TrimSpace(a.StarBullet); bullet != "" {
		fmt.Fprintln(w, bullet)
		fmt.Fprintln(w)
	}

	n := len(a.Cluster.Contributions)
	fmt.Fprintf(w, "**Evidence:** %d commit%s", n, plural(n))
	if len(a.EvidenceRefs) > 0 {
		fmt.Fprintf(w, ", refs: %s", strings.Join(a.EvidenceRefs, ", "))
	}
	if a.Confidence > 0 {
		fmt.Fprintf(w, " — confidence %.0f%%", a.Confidence*100)
	}
	fmt.Fprintln(w)

	if len(repoNames) > 1 {
		fmt.Fprintf(w, "**Spanned repos:** %s\n", strings.Join(repoNames, ", "))
	}
	fmt.Fprintln(w)
	return nil
}

func niceRange(s, e time.Time) string {
	if s.Equal(e) || s.Format(dateFmt) == e.Format(dateFmt) {
		return s.Format(dateFmt)
	}
	return s.Format(dateFmt) + " – " + e.Format(dateFmt)
}

func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}
