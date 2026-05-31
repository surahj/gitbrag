package llm

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func sampleContribs() []model.Contribution {
	t1 := time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2025, 2, 20, 10, 0, 0, 0, time.UTC)
	t3 := time.Date(2025, 3, 10, 10, 0, 0, 0, time.UTC)
	return []model.Contribution{
		{
			Repo: "/code/myrepo", SHA: "aaaaaaaabbbb1111", Date: t1,
			Message:      "feat(payments): add stripe webhook handler\n\nProcesses incoming webhooks.",
			FilesChanged: []string{"internal/payments/webhook.go", "internal/payments/webhook_test.go"},
			LinesAdded:   180, LinesRemoved: 4,
		},
		{
			Repo: "/code/myrepo", SHA: "ccccccccdddd2222", Date: t2,
			Message:      "fix(auth): refresh token race",
			FilesChanged: []string{"internal/auth/refresh.go"},
			LinesAdded:   12, LinesRemoved: 8,
		},
		{
			Repo: "/code/myrepo", SHA: "eeeeeeeffff33333", Date: t3,
			Message:      "refactor checkout service for clarity",
			FilesChanged: []string{"internal/checkout/handler.go", "internal/checkout/types.go", "cmd/server/main.go"},
			LinesAdded:   240, LinesRemoved: 120,
		},
	}
}

func TestBuildRepoPrompt_IncludesCoreFacts(t *testing.T) {
	prompt, err := BuildRepoPrompt("/code/myrepo", sampleContribs())
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	wants := []string{
		"Repository: myrepo",   // basename, not absolute path
		"2025-01-15",           // earliest
		"2025-03-10",           // latest
		"Author commit count: 3",
		"+432 / -132",          // aggregate stats
		"add stripe webhook handler", // commit message body
		"refresh token race",
		"refactor checkout service",
	}
	for _, w := range wants {
		if !strings.Contains(prompt, w) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", w, prompt)
		}
	}
}

func TestBuildRepoPrompt_GroupsFileAreasByTopTwoSegments(t *testing.T) {
	prompt, err := BuildRepoPrompt("/code/myrepo", sampleContribs())
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	// 2 files in payments, 1 in auth, 2 in checkout, 1 in cmd/server.
	wants := []string{
		"internal/payments/ (2 file changes)",
		"internal/auth/ (1 file change)",
		"internal/checkout/ (2 file changes)",
		"cmd/server/ (1 file change)",
	}
	for _, w := range wants {
		if !strings.Contains(prompt, w) {
			t.Errorf("prompt missing area %q\n--- prompt ---\n%s", w, prompt)
		}
	}
}

func TestBuildRepoPrompt_OmitsAbsoluteRepoPath(t *testing.T) {
	prompt, err := BuildRepoPrompt("/code/myrepo", sampleContribs())
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	if strings.Contains(prompt, "/code/myrepo") {
		t.Errorf("prompt should not leak absolute repo path, but contains it:\n%s", prompt)
	}
}

func TestBuildRepoPrompt_SortsSamplesByImportance(t *testing.T) {
	prompt, err := BuildRepoPrompt("/code/myrepo", sampleContribs())
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	// Refactor is biggest diff → should appear before payments → before auth.
	iRefactor := strings.Index(prompt, "refactor checkout service")
	iPayments := strings.Index(prompt, "add stripe webhook handler")
	iAuth := strings.Index(prompt, "refresh token race")
	if !(iRefactor >= 0 && iRefactor < iPayments && iPayments < iAuth) {
		t.Errorf("expected sample order: refactor < payments < auth; got positions %d, %d, %d", iRefactor, iPayments, iAuth)
	}
}

func TestBuildRepoPrompt_CapsSampleCount(t *testing.T) {
	contribs := make([]model.Contribution, MaxSampleCommits+10)
	t0 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	for i := range contribs {
		contribs[i] = model.Contribution{
			Repo:         "/code/myrepo",
			SHA:          fmt.Sprintf("%040d", i),
			Date:         t0.AddDate(0, 0, i),
			Message:      fmt.Sprintf("commit number %d with a unique tag SENTINEL_%d", i, i),
			FilesChanged: []string{"a/b/file.go"},
			LinesAdded:   1,
		}
	}
	prompt, err := BuildRepoPrompt("/code/myrepo", contribs)
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	// Past MaxSampleCommits we should have dropped commits — verify at least
	// one of the trailing sentinels isn't there.
	dropped := fmt.Sprintf("SENTINEL_%d", MaxSampleCommits+5)
	if strings.Contains(prompt, dropped) {
		t.Errorf("expected commit %q to be dropped (cap is %d)", dropped, MaxSampleCommits)
	}
}

func TestBuildRepoPrompt_EmptyContribsErrors(t *testing.T) {
	_, err := BuildRepoPrompt("/code/myrepo", nil)
	if err == nil {
		t.Fatal("expected error for empty contribs")
	}
}

func TestBuildRepoPrompt_IncludesPRDataWhenPresent(t *testing.T) {
	t0 := time.Date(2025, 1, 15, 10, 0, 0, 0, time.UTC)
	pr := 142
	contribs := []model.Contribution{
		{
			Repo: "/code/myrepo", SHA: "aaaaaaaabbbb1111", Date: t0,
			Message:       "wip: stripe webhook",
			FilesChanged:  []string{"payments/webhook.go"},
			LinesAdded:    180, LinesRemoved: 4,
			PRNumber:      &pr,
			PRTitle:       "Add idempotent stripe webhook handler",
			PRDescription: "Implements dedup keyed on Stripe event ID; fixes the duplicate-charge incident from last week.",
		},
	}
	prompt, err := BuildRepoPrompt("/code/myrepo", contribs)
	if err != nil {
		t.Fatalf("BuildRepoPrompt: %v", err)
	}
	wants := []string{
		"PR #142",
		"PR: Add idempotent stripe webhook handler",
		"Implements dedup keyed on Stripe event ID",
	}
	for _, w := range wants {
		if !strings.Contains(prompt, w) {
			t.Errorf("prompt missing %q\n--- prompt ---\n%s", w, prompt)
		}
	}
}

func TestAccomplishmentsSchema_IsValidJSON(t *testing.T) {
	var v any
	if err := json.Unmarshal(AccomplishmentsSchema(), &v); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}
}

func TestDecodeAccomplishments_RoundTrip(t *testing.T) {
	raw := `  {
		"accomplishments": [
			{
				"title": "Built the checkout migration",
				"star_bullet": "Led migration of checkout flow ...",
				"confidence": 0.78,
				"evidence_refs": ["aaaa1111", "bbbb2222"]
			},
			{
				"title": "Refactored auth refresh",
				"star_bullet": "Eliminated a token-refresh race ...",
				"confidence": 0.55,
				"evidence_refs": ["cccc3333"]
			}
		]
	}`
	got, err := DecodeAccomplishments(raw)
	if err != nil {
		t.Fatalf("DecodeAccomplishments: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d bullets, want 2", len(got))
	}
	if got[0].Title != "Built the checkout migration" || got[0].Confidence != 0.78 || len(got[0].EvidenceRefs) != 2 {
		t.Errorf("unexpected first bullet: %+v", got[0])
	}
	if got[1].Title != "Refactored auth refresh" {
		t.Errorf("unexpected second bullet: %+v", got[1])
	}
}

func TestDecodeAccomplishments_RejectsBadJSON(t *testing.T) {
	if _, err := DecodeAccomplishments("not json"); err == nil {
		t.Fatal("expected decode error")
	}
}

func TestDecodeAccomplishments_EmptyListIsValid(t *testing.T) {
	got, err := DecodeAccomplishments(`{"accomplishments": []}`)
	if err != nil {
		t.Fatalf("DecodeAccomplishments: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("expected empty slice, got %+v", got)
	}
}
