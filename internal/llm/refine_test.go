package llm

import (
	"strings"
	"testing"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func TestBuildRefinePrompt_ContainsOriginalAndFeedback(t *testing.T) {
	a := model.Accomplishment{
		Title:        "Mass Crediting System",
		Narrative:    "Built a mass crediting system.",
		KeyWork:      []string{"Built mass crediting (abc12345)"},
		ResumeBullet: "Developed a mass crediting system.",
		EvidenceRefs: []string{"abc12345"},
	}
	prompt, err := BuildRefinePrompt(a, "This also fixed a balance bug, mention that.")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, want := range []string{"Mass Crediting System", "abc12345", "balance bug"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt missing %q", want)
		}
	}
}

func TestDecodeRefine_Valid(t *testing.T) {
	raw := `{"title":"Revised Title","narrative":"Para.","key_work":["did thing (abc12345)"],"impact":"","file_areas":["app/"],"resume_bullet":"Revised bullet.","evidence_refs":["abc12345"],"confidence":0.9,"significance":"notable"}`
	b, err := DecodeRefine(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if b.Title != "Revised Title" {
		t.Errorf("unexpected title: %q", b.Title)
	}
	if b.ResumeBullet != "Revised bullet." {
		t.Errorf("unexpected resume_bullet: %q", b.ResumeBullet)
	}
}

func TestDecodeRefine_Invalid(t *testing.T) {
	if _, err := DecodeRefine("not json"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
