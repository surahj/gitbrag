package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"text/template"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

var mergePromptTmpl = template.Must(
	template.New("merge.tmpl").Parse(mustReadTemplate("templates/merge.tmpl")),
)

// MergeSchema returns the JSON schema for the merge LLM call.
func MergeSchema() []byte {
	b, err := templatesFS.ReadFile("templates/schema_merge.json")
	if err != nil {
		panic(fmt.Errorf("llm: embed read merge schema: %w", err))
	}
	return b
}

// MergedTheme is the LLM-synthesized portion of a cross-repo accomplishment.
// Mechanical fields (key_work, file_areas, evidence_refs, confidence,
// significance) are derived without LLM by the clustering package.
type MergedTheme struct {
	Title        string `json:"title"`
	Narrative    string `json:"narrative"`
	ResumeBullet string `json:"resume_bullet"`
	Impact       string `json:"impact"`
}

// DecodeMerge parses the JSON envelope returned by the merge LLM call.
func DecodeMerge(raw string) (*MergedTheme, error) {
	var m MergedTheme
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &m); err != nil {
		return nil, fmt.Errorf("decode merge response: %w", err)
	}
	return &m, nil
}

type mergePromptData struct {
	Repos      []mergeRepoData
	AllEvidence string // pre-joined evidence SHAs, empty if none
}

type mergeRepoData struct {
	Name    string
	KeyWork []string
}

// BuildMergePrompt constructs the LLM prompt for re-synthesizing a group of
// related accomplishments (from different repos) into a single cross-repo theme.
func BuildMergePrompt(group []model.Accomplishment) (string, error) {
	if len(group) == 0 {
		return "", fmt.Errorf("BuildMergePrompt: empty group")
	}

	evidenceSet := map[string]bool{}
	repos := make([]mergeRepoData, len(group))
	for i, a := range group {
		name := filepath.Base(a.Cluster.Name)
		if len(a.Cluster.Repos) > 0 {
			name = filepath.Base(a.Cluster.Repos[0])
		}
		repos[i] = mergeRepoData{Name: name, KeyWork: a.KeyWork}
		for _, ref := range a.EvidenceRefs {
			if ref = strings.TrimSpace(ref); ref != "" {
				evidenceSet[ref] = true
			}
		}
	}

	allEvidence := make([]string, 0, len(evidenceSet))
	for ref := range evidenceSet {
		allEvidence = append(allEvidence, ref)
	}
	sort.Strings(allEvidence)

	data := mergePromptData{
		Repos:       repos,
		AllEvidence: strings.Join(allEvidence, ", "),
	}

	var buf bytes.Buffer
	if err := mergePromptTmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("BuildMergePrompt: render: %w", err)
	}
	return buf.String(), nil
}
