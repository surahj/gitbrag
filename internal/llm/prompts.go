package llm

import (
	"bytes"
	"embed"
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

//go:embed templates/repo.tmpl templates/schema_accomplishments.json templates/summary.tmpl templates/schema_summary.json templates/merge.tmpl templates/schema_merge.json templates/refine.tmpl templates/schema_refine.json
var templatesFS embed.FS

var repoPromptTmpl = template.Must(
	template.New("repo.tmpl").Parse(mustReadTemplate("templates/repo.tmpl")),
)

func mustReadTemplate(path string) string {
	b, err := templatesFS.ReadFile(path)
	if err != nil {
		panic(fmt.Errorf("llm: embed read %s: %w", path, err))
	}
	return string(b)
}

// AccomplishmentsSchema returns the JSON schema callers should hand to
// Provider.Complete via CompletionRequest.JSONSchema. The schema asks for a
// list of distinct STAR bullets (one per theme) rather than a single bullet,
// so a multi-month repo doesn't get over-compressed.
func AccomplishmentsSchema() []byte {
	b, err := templatesFS.ReadFile("templates/schema_accomplishments.json")
	if err != nil {
		// embed.FS lookups are static, so a missing file is a build-time bug.
		panic(fmt.Errorf("llm: embed read schema: %w", err))
	}
	return b
}

// AccomplishmentBullet is one decoded theme entry. The fields mirror
// schema_accomplishments.json one-for-one. Multiple bullets per repo response.
type AccomplishmentBullet struct {
	Title        string   `json:"title"`
	Narrative    string   `json:"narrative"`
	KeyWork      []string `json:"key_work"`
	Impact       string   `json:"impact"`
	FileAreas    []string `json:"file_areas"`
	ResumeBullet string   `json:"resume_bullet"`
	EvidenceRefs []string `json:"evidence_refs"`
	Confidence   float64  `json:"confidence"`
	Significance string   `json:"significance"` // "headline" | "notable" | "routine"
}

type accomplishmentsEnvelope struct {
	Accomplishments []AccomplishmentBullet `json:"accomplishments"`
}

// DecodeAccomplishments parses Provider.Complete output into the bullet list.
// Tolerant of leading/trailing whitespace; intolerant of anything else.
func DecodeAccomplishments(raw string) ([]AccomplishmentBullet, error) {
	var env accomplishmentsEnvelope
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &env); err != nil {
		return nil, fmt.Errorf("decode accomplishments response: %w", err)
	}
	return env.Accomplishments, nil
}

// MaxSampleCommits caps how many full commit messages the prompt embeds.
// Set high enough that the LLM has visibility into most of a busy repo's
// distinct workstreams; the model already handles long contexts and the
// cost difference is marginal for the quality bump.
const MaxSampleCommits = 60

// MaxFileAreas caps how many file-area buckets the prompt lists.
const MaxFileAreas = 20

// BuildRepoPrompt assembles the LLM prompt for a single repository's
// contributions. v0.1 produces one prompt per repo (no cross-repo clustering);
// the clustering-aware variant lands in feat-016.
//
// Privacy invariant (PRD §5.5.4): this function reads only model.Contribution
// fields. The Contribution type holds no file contents, diff bodies, or
// secrets — TestContribution_NoForbiddenFields in the model package guards
// the schema so we can't accidentally widen the surface.
func BuildRepoPrompt(repoPath string, contribs []model.Contribution) (string, error) {
	if len(contribs) == 0 {
		return "", errors.New("BuildRepoPrompt: no contributions to summarize")
	}
	data := aggregateRepo(repoPath, contribs)
	var buf bytes.Buffer
	if err := repoPromptTmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("BuildRepoPrompt: render: %w", err)
	}
	return buf.String(), nil
}

type repoPromptData struct {
	Repo         string
	StartDate    string
	EndDate      string
	TotalCommits int
	LinesAdded   int
	LinesRemoved int
	FileAreas    []fileAreaTally
	Samples      []sampleCommit
}

type fileAreaTally struct {
	Path  string
	Count int
}

type sampleCommit struct {
	SHA           string
	Date          string
	Message       string
	LinesAdded    int
	LinesRemoved  int
	PRNumber      *int
	PRTitle       string
	PRDescription string
}

func aggregateRepo(repoPath string, contribs []model.Contribution) repoPromptData {
	var earliest, latest time.Time
	var added, removed int
	areas := map[string]int{}
	for _, c := range contribs {
		if earliest.IsZero() || c.Date.Before(earliest) {
			earliest = c.Date
		}
		if latest.IsZero() || c.Date.After(latest) {
			latest = c.Date
		}
		added += c.LinesAdded
		removed += c.LinesRemoved
		for _, f := range c.FilesChanged {
			areas[topDir(f)]++
		}
	}

	tallies := make([]fileAreaTally, 0, len(areas))
	for p, n := range areas {
		tallies = append(tallies, fileAreaTally{Path: p, Count: n})
	}
	sort.Slice(tallies, func(i, j int) bool {
		if tallies[i].Count != tallies[j].Count {
			return tallies[i].Count > tallies[j].Count
		}
		return tallies[i].Path < tallies[j].Path
	})
	if len(tallies) > MaxFileAreas {
		tallies = tallies[:MaxFileAreas]
	}

	sorted := make([]model.Contribution, len(contribs))
	copy(sorted, contribs)
	sort.SliceStable(sorted, func(i, j int) bool {
		return importance(sorted[i]) > importance(sorted[j])
	})
	n := MaxSampleCommits
	if n > len(sorted) {
		n = len(sorted)
	}
	samples := make([]sampleCommit, n)
	for i := 0; i < n; i++ {
		s := sorted[i]
		samples[i] = sampleCommit{
			SHA:           shortSHA(s.SHA),
			Date:          s.Date.Format("2006-01-02"),
			Message:       strings.TrimSpace(s.Message),
			LinesAdded:    s.LinesAdded,
			LinesRemoved: s.LinesRemoved,
			PRNumber:      s.PRNumber,
			PRTitle:       strings.TrimSpace(s.PRTitle),
			PRDescription: strings.TrimSpace(s.PRDescription),
		}
	}

	return repoPromptData{
		Repo:         filepath.Base(repoPath),
		StartDate:    earliest.Format("2006-01-02"),
		EndDate:      latest.Format("2006-01-02"),
		TotalCommits: len(contribs),
		LinesAdded:   added,
		LinesRemoved: removed,
		FileAreas:    tallies,
		Samples:      samples,
	}
}

// importance heuristic: bigger diffs and longer messages win. Crude but
// effective at floating "real" work above one-liners and chore commits.
func importance(c model.Contribution) int {
	return c.LinesAdded + c.LinesRemoved + len(c.Message)/10
}

// topDir buckets a file path into up to two leading path segments so the
// prompt's "file areas" list groups related changes (e.g. `internal/cli/`).
func topDir(path string) string {
	parts := strings.Split(path, "/")
	switch {
	case len(parts) >= 3:
		return parts[0] + "/" + parts[1] + "/"
	case len(parts) == 2:
		return parts[0] + "/"
	default:
		return "(root)"
	}
}

func shortSHA(sha string) string {
	if len(sha) > 8 {
		return sha[:8]
	}
	return sha
}
