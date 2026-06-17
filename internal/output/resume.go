package output

import (
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// ResumeReport renders just the resume bullets — one line per theme, ordered
// most-significant-first — as a flat Markdown list suitable for pasting
// directly into a resume or LinkedIn "experience" section. Routine themes
// are already filtered out upstream by the time a report reaches here.
type ResumeReport struct {
	GeneratedAt     time.Time
	Accomplishments []model.Accomplishment
}

// Render writes the resume bullet list to w.
func (r ResumeReport) Render(w io.Writer) error {
	if _, err := fmt.Fprintln(w, "# Resume bullets"); err != nil {
		return err
	}
	fmt.Fprintf(w, "*Generated %s*\n\n", r.GeneratedAt.Format(dateFmt))

	sorted := make([]model.Accomplishment, len(r.Accomplishments))
	copy(sorted, r.Accomplishments)
	sort.SliceStable(sorted, func(i, j int) bool {
		ri, rj := resumeSigRank(sorted[i].Significance), resumeSigRank(sorted[j].Significance)
		if ri != rj {
			return ri > rj
		}
		return sorted[i].Cluster.EndDate.After(sorted[j].Cluster.EndDate)
	})

	for _, a := range sorted {
		bullet := strings.TrimSpace(a.ResumeBullet)
		if bullet == "" {
			continue
		}
		fmt.Fprintf(w, "- %s\n", bullet)
	}
	return nil
}

func resumeSigRank(s string) int {
	switch s {
	case "headline":
		return 3
	case "routine":
		return 1
	default: // notable, empty, or unexpected — fail open toward visibility
		return 2
	}
}
