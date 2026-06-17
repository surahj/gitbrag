package output

import (
	"encoding/json"
	"io"
	"path/filepath"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// JSONReport renders the same Accomplishments as MarkdownReport into a
// structured JSON document for downstream tooling. It exposes a clean,
// stable shape rather than model.Accomplishment directly — callers should
// not need to know about internal types like model.Cluster.
type JSONReport struct {
	GeneratedAt     time.Time
	Accomplishments []model.Accomplishment
	HiddenThemes    int
	HiddenRepos     []string
}

type jsonDocument struct {
	GeneratedAt     string             `json:"generated_at"`
	StartDate       string             `json:"start_date,omitempty"`
	EndDate         string             `json:"end_date,omitempty"`
	Accomplishments []jsonAccomplishment `json:"accomplishments"`
	HiddenThemes    int                `json:"hidden_themes,omitempty"`
	HiddenRepos     []string           `json:"hidden_repos,omitempty"`
}

type jsonAccomplishment struct {
	Repos        []string `json:"repos"`
	StartDate    string   `json:"start_date"`
	EndDate      string   `json:"end_date"`
	CommitCount  int      `json:"commit_count"`
	Title        string   `json:"title"`
	Narrative    string   `json:"narrative"`
	KeyWork      []string `json:"key_work"`
	Impact       string   `json:"impact,omitempty"`
	FileAreas    []string `json:"file_areas,omitempty"`
	ResumeBullet string   `json:"resume_bullet"`
	EvidenceRefs []string `json:"evidence_refs,omitempty"`
	Confidence   float64  `json:"confidence"`
	Significance string   `json:"significance,omitempty"`
}

// Render writes the report as indented JSON to w.
func (r JSONReport) Render(w io.Writer) error {
	doc := jsonDocument{
		GeneratedAt:     r.GeneratedAt.Format(dateFmt),
		Accomplishments: make([]jsonAccomplishment, len(r.Accomplishments)),
		HiddenThemes:    r.HiddenThemes,
		HiddenRepos:     r.HiddenRepos,
	}
	start, end := r.overallRange()
	if !start.IsZero() {
		doc.StartDate = start.Format(dateFmt)
		doc.EndDate = end.Format(dateFmt)
	}
	for i, a := range r.Accomplishments {
		repoNames := make([]string, len(a.Cluster.Repos))
		for j, repo := range a.Cluster.Repos {
			repoNames[j] = filepath.Base(repo)
		}
		doc.Accomplishments[i] = jsonAccomplishment{
			Repos:        repoNames,
			StartDate:    a.Cluster.StartDate.Format(dateFmt),
			EndDate:      a.Cluster.EndDate.Format(dateFmt),
			CommitCount:  len(a.Cluster.Contributions),
			Title:        a.Title,
			Narrative:    a.Narrative,
			KeyWork:      a.KeyWork,
			Impact:       a.Impact,
			FileAreas:    a.FileAreas,
			ResumeBullet: a.ResumeBullet,
			EvidenceRefs: a.EvidenceRefs,
			Confidence:   a.Confidence,
			Significance: a.Significance,
		}
	}

	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(doc)
}

func (r JSONReport) overallRange() (time.Time, time.Time) {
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
