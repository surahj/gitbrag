package llm

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

var refinePromptTmpl = template.Must(
	template.New("refine.tmpl").Parse(mustReadTemplate("templates/refine.tmpl")),
)

// RefineSchema returns the JSON schema for the interactive-refinement LLM
// call (feat-018).
func RefineSchema() []byte {
	b, err := templatesFS.ReadFile("templates/schema_refine.json")
	if err != nil {
		panic(fmt.Errorf("llm: embed read refine schema: %w", err))
	}
	return b
}

type refinePromptData struct {
	Title        string
	Narrative    string
	KeyWork      []string
	Impact       string
	FileAreas    []string
	ResumeBullet string
	EvidenceRefs []string
	Feedback     string
}

// BuildRefinePrompt assembles the prompt for regenerating a single
// accomplishment based on direct engineer feedback gathered during
// interactive review.
func BuildRefinePrompt(a model.Accomplishment, feedback string) (string, error) {
	data := refinePromptData{
		Title:        a.Title,
		Narrative:    a.Narrative,
		KeyWork:      a.KeyWork,
		Impact:       a.Impact,
		FileAreas:    a.FileAreas,
		ResumeBullet: a.ResumeBullet,
		EvidenceRefs: a.EvidenceRefs,
		Feedback:     feedback,
	}
	var buf bytes.Buffer
	if err := refinePromptTmpl.Execute(&buf, data); err != nil {
		return "", fmt.Errorf("BuildRefinePrompt: render: %w", err)
	}
	return buf.String(), nil
}

// DecodeRefine parses the JSON response from a refine LLM call. Reuses
// AccomplishmentBullet's shape since schema_refine.json mirrors the same
// single-item fields as schema_accomplishments.json.
func DecodeRefine(raw string) (*AccomplishmentBullet, error) {
	var b AccomplishmentBullet
	if err := json.Unmarshal([]byte(strings.TrimSpace(raw)), &b); err != nil {
		return nil, fmt.Errorf("decode refine response: %w", err)
	}
	return &b, nil
}
