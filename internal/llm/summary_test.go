package llm

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mkAccomplishment(repoPath, title, bullet string, commits int) model.Accomplishment {
	contribs := make([]model.Contribution, commits)
	for i := range contribs {
		contribs[i] = model.Contribution{SHA: "fakesha", Date: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	}
	return model.Accomplishment{
		Title:        title,
		ResumeBullet: bullet,
		Cluster: model.Cluster{
			Name:          repoPath,
			Repos:         []string{repoPath},
			StartDate:     time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
			EndDate:       time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC),
			Contributions: contribs,
		},
	}
}

func TestBuildSummaryPrompt_OrdersReposByCommitCount(t *testing.T) {
	accs := []model.Accomplishment{
		mkAccomplishment("/code/tiny", "Tiny fix", "Fixed a tiny thing.", 3),
		mkAccomplishment("/code/huge", "Big migration", "Migrated everything.", 80),
		mkAccomplishment("/code/medium", "Medium work", "Did medium work.", 20),
	}
	prompt, err := BuildSummaryPrompt(accs)
	if err != nil {
		t.Fatalf("BuildSummaryPrompt: %v", err)
	}
	iHuge := strings.Index(prompt, "[huge]")
	iMed := strings.Index(prompt, "[medium]")
	iTiny := strings.Index(prompt, "[tiny]")
	if !(iHuge >= 0 && iHuge < iMed && iMed < iTiny) {
		t.Errorf("expected huge < medium < tiny order; got %d, %d, %d", iHuge, iMed, iTiny)
	}
}

func TestBuildSummaryPrompt_IncludesAggregateStats(t *testing.T) {
	accs := []model.Accomplishment{
		mkAccomplishment("/code/a", "Title A", "Bullet A.", 10),
		mkAccomplishment("/code/a", "Title A2", "Bullet A2.", 10), // same repo
		mkAccomplishment("/code/b", "Title B", "Bullet B.", 5),
	}
	prompt, err := BuildSummaryPrompt(accs)
	if err != nil {
		t.Fatalf("BuildSummaryPrompt: %v", err)
	}
	// 2 repos, 3 themes, 15 commits (10+5; same-repo contributions are counted once).
	wants := []string{
		"Repositories surveyed: 2",
		"3 themes total",
		"15 commits",
	}
	for _, w := range wants {
		if !strings.Contains(prompt, w) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", w, prompt)
		}
	}
}

func TestBuildSummaryPrompt_EmptyErrors(t *testing.T) {
	if _, err := BuildSummaryPrompt(nil); err == nil {
		t.Fatal("expected error for empty input")
	}
}

func TestSummarySchema_IsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(SummarySchema(), &v); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
}

func TestDecodeSummary_RoundTrip(t *testing.T) {
	raw := `  {"summary": "Built a thing.\n\nFixed another thing."}  `
	got, err := DecodeSummary(raw)
	if err != nil {
		t.Fatalf("DecodeSummary: %v", err)
	}
	if got != "Built a thing.\n\nFixed another thing." {
		t.Errorf("unexpected summary text: %q", got)
	}
}

func TestDecodeSummary_RejectsBadJSON(t *testing.T) {
	if _, err := DecodeSummary("not json"); err == nil {
		t.Fatal("expected decode error")
	}
}
