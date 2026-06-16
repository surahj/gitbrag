package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mkContrib(sha string) model.Contribution {
	return model.Contribution{SHA: sha, Date: time.Now()}
}

func TestSanitize_DropsFabricatedEvidenceSHAs(t *testing.T) {
	contribs := []model.Contribution{
		mkContrib("aaaaaaaa1111"),
		mkContrib("bbbbbbbb2222"),
	}
	bullets := []AccomplishmentBullet{{
		Title:        "test",
		EvidenceRefs: []string{"aaaaaaaa", "123456ab", "bbbbbbbb", "deadbeef"},
	}}
	out := Sanitize(bullets, contribs)
	got := out[0].EvidenceRefs
	want := []string{"aaaaaaaa", "bbbbbbbb"}
	if len(got) != len(want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ref %d: got %q want %q", i, got[i], want[i])
		}
	}
}

func TestSanitize_StripsFabricatedTrailingSHAsKeepsText(t *testing.T) {
	contribs := []model.Contribution{mkContrib("aaaaaaaa1111")}
	bullets := []AccomplishmentBullet{{
		KeyWork: []string{
			"Built the webhook handler (aaaaaaaa)",
			"Wrote unit tests (123456ab)", // fake SHA — strip citation, keep text
		},
	}}
	out := Sanitize(bullets, contribs)
	if out[0].KeyWork[0] != "Built the webhook handler (aaaaaaaa)" {
		t.Errorf("real-SHA citation should be untouched, got %q", out[0].KeyWork[0])
	}
	if out[0].KeyWork[1] != "Wrote unit tests" {
		t.Errorf("fake-SHA citation should be stripped, got %q", out[0].KeyWork[1])
	}
}

func TestSanitize_CollapsesAllSameSHABullets(t *testing.T) {
	contribs := []model.Contribution{mkContrib("e6dd9009ffff")}
	bullets := []AccomplishmentBullet{{
		KeyWork: []string{
			"Created the initial repository (e6dd9009)",
			"Defined the database schema (e6dd9009)",
			"Developed core models (e6dd9009)",
			"Set up foundational controllers (e6dd9009)",
		},
	}}
	out := Sanitize(bullets, contribs)
	if len(out[0].KeyWork) != 1 {
		t.Fatalf("expected 1 bullet (all same SHA), got %d: %v", len(out[0].KeyWork), out[0].KeyWork)
	}
	if !strings.Contains(out[0].KeyWork[0], "initial repository") {
		t.Errorf("expected the first bullet kept, got %q", out[0].KeyWork[0])
	}
}

func TestSanitize_KeepsMultipleDistinctSHABullets(t *testing.T) {
	contribs := []model.Contribution{
		mkContrib("aaaaaaaa1111"),
		mkContrib("bbbbbbbb2222"),
	}
	bullets := []AccomplishmentBullet{{
		KeyWork: []string{
			"Built webhook handler (aaaaaaaa)",
			"Added retry logic (bbbbbbbb)",
		},
	}}
	out := Sanitize(bullets, contribs)
	if len(out[0].KeyWork) != 2 {
		t.Errorf("multi-SHA bullets should not collapse, got %d: %v", len(out[0].KeyWork), out[0].KeyWork)
	}
}

func TestSanitize_StripsLeadingMarkdownHeaders(t *testing.T) {
	narrative := "### Key Work:\n## Implementation\n\nBefore this work, the system was broken. After, it was fixed."
	bullets := []AccomplishmentBullet{{Narrative: narrative}}
	out := Sanitize(bullets, nil)
	got := out[0].Narrative
	if strings.HasPrefix(got, "#") {
		t.Errorf("leading headers should be stripped, got %q", got)
	}
	if !strings.HasPrefix(got, "Before this work") {
		t.Errorf("body should be preserved, got %q", got)
	}
}

func TestSanitize_LeavesInlineHeadersAlone(t *testing.T) {
	narrative := "First paragraph stays.\n\n## A later header stays too.\n\nMore prose."
	bullets := []AccomplishmentBullet{{Narrative: narrative}}
	out := Sanitize(bullets, nil)
	if !strings.Contains(out[0].Narrative, "## A later header stays too.") {
		t.Errorf("mid-body headers should be left alone, got %q", out[0].Narrative)
	}
}

func TestSanitize_EmptyInputIsSafe(t *testing.T) {
	out := Sanitize(nil, nil)
	if out == nil {
		t.Fatal("Sanitize should return a non-nil slice")
	}
	if len(out) != 0 {
		t.Errorf("expected empty slice, got %d", len(out))
	}
}

func TestFilterBySignificance_DefaultFloorHidesRoutine(t *testing.T) {
	bullets := []AccomplishmentBullet{
		{Title: "big", Significance: SigHeadline},
		{Title: "solid", Significance: SigNotable},
		{Title: "plumbing", Significance: SigRoutine},
		{Title: "scaffold", Significance: SigRoutine},
	}
	kept, hidden := FilterBySignificance(bullets, SigNotable)
	if hidden != 2 {
		t.Errorf("expected 2 hidden, got %d", hidden)
	}
	if len(kept) != 2 {
		t.Fatalf("expected 2 kept, got %d", len(kept))
	}
	if kept[0].Title != "big" || kept[1].Title != "solid" {
		t.Errorf("wrong kept set: %+v", kept)
	}
}

func TestFilterBySignificance_IncludeRoutineFloorKeepsAll(t *testing.T) {
	bullets := []AccomplishmentBullet{
		{Significance: SigHeadline},
		{Significance: SigNotable},
		{Significance: SigRoutine},
	}
	kept, hidden := FilterBySignificance(bullets, SigRoutine)
	if hidden != 0 || len(kept) != 3 {
		t.Errorf("routine floor should keep all: kept=%d hidden=%d", len(kept), hidden)
	}
}

func TestFilterBySignificance_HeadlineFloorIsHighlightReel(t *testing.T) {
	bullets := []AccomplishmentBullet{
		{Significance: SigHeadline},
		{Significance: SigNotable},
		{Significance: SigRoutine},
	}
	kept, hidden := FilterBySignificance(bullets, SigHeadline)
	if len(kept) != 1 || hidden != 2 {
		t.Errorf("headline floor should keep only headline: kept=%d hidden=%d", len(kept), hidden)
	}
}

func TestFilterBySignificance_UnknownTagFailsOpen(t *testing.T) {
	// A missing/garbled significance must NOT be hidden under the default floor.
	bullets := []AccomplishmentBullet{
		{Title: "untagged", Significance: ""},
		{Title: "garbled", Significance: "kinda-important"},
	}
	kept, hidden := FilterBySignificance(bullets, SigNotable)
	if hidden != 0 || len(kept) != 2 {
		t.Errorf("unknown tags should be kept (fail-open) under notable floor: kept=%d hidden=%d", len(kept), hidden)
	}
}

func TestForceRoutineForScaffolding_DemotesSingleCommitScaffold(t *testing.T) {
	contribs := []model.Contribution{mkContrib("e6dd9009ffff")}
	bullets := []AccomplishmentBullet{{
		Title:        "Initial project setup for ezipay-service",
		Significance: SigNotable, // LLM over-rated it
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigRoutine {
		t.Errorf("single-commit scaffolding should be forced routine, got %q", out[0].Significance)
	}
}

func TestForceRoutineForScaffolding_KeepsSingleCommitHeadline(t *testing.T) {
	// A 1-commit theme the model was confident enough to call headline is
	// respected — the backstop never fights a headline.
	contribs := []model.Contribution{mkContrib("aaaaaaaa1111")}
	bullets := []AccomplishmentBullet{{
		Title:        "Add idempotent settlement reconciliation across providers",
		Significance: SigHeadline,
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigHeadline {
		t.Errorf("single-commit headline should keep its tag, got %q", out[0].Significance)
	}
}

func TestBackstop_DemotesSingleCommitNonHeadline(t *testing.T) {
	// The key fix: a 1-commit theme the model rated merely "notable" is
	// plumbing — force it to routine even without scaffolding language.
	contribs := []model.Contribution{mkContrib("b743cfefffff")}
	bullets := []AccomplishmentBullet{{
		Title:        "Deposit and Withdrawal Reporting Feature",
		Narrative:    "Implemented the capability to send deposit and withdrawal requests to the reporting system.",
		Significance: SigNotable,
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigRoutine {
		t.Errorf("single-commit non-headline theme should be forced routine, got %q", out[0].Significance)
	}
}

func TestBackstop_ScaffoldingOverridesHeadline(t *testing.T) {
	// Real failure from the choplife run: gpt-4o-mini tagged ezipay's
	// single-commit project setup as headline. Scaffolding is never a
	// headline; the backstop must demote it even past the headline exemption.
	contribs := []model.Contribution{mkContrib("e6dd9009ffff")}
	bullets := []AccomplishmentBullet{{
		Title:        "Ezipay service implementation",
		Narrative:    "The initial implementation of the Ezipay service established a foundational codebase. This commit set up the project structure, created necessary directories, and included essential files.",
		Significance: SigHeadline,
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigRoutine {
		t.Errorf("single-commit scaffolding tagged headline should be forced routine, got %q", out[0].Significance)
	}
}

func TestBackstop_KeepsMultiCommitNotable(t *testing.T) {
	// A theme backed by several commits keeps the model's notable tag.
	contribs := []model.Contribution{mkContrib("aaaa1111"), mkContrib("bbbb2222"), mkContrib("cccc3333"), mkContrib("dddd4444")}
	bullets := []AccomplishmentBullet{{
		Title:        "Multi-provider SMS integration with scheduling",
		Significance: SigNotable,
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigNotable {
		t.Errorf("multi-commit notable should be preserved, got %q", out[0].Significance)
	}
}

func TestForceRoutineForScaffolding_KeepsMultiCommitScaffoldText(t *testing.T) {
	// "scaffolding" language in a large project must NOT be demoted.
	contribs := []model.Contribution{mkContrib("aaaa1111"), mkContrib("bbbb2222"), mkContrib("cccc3333")}
	bullets := []AccomplishmentBullet{{
		Title:        "Rebuilt the bootstrap pipeline for the deployment system",
		Significance: SigNotable,
	}}
	out := Sanitize(bullets, contribs)
	if out[0].Significance != SigNotable {
		t.Errorf("multi-commit work should keep its tag despite scaffold-ish text, got %q", out[0].Significance)
	}
}

func TestValidSignificanceFloor(t *testing.T) {
	for _, ok := range []string{"headline", "notable", "routine"} {
		if !ValidSignificanceFloor(ok) {
			t.Errorf("%q should be valid", ok)
		}
	}
	for _, bad := range []string{"", "high", "Headline", "low"} {
		if ValidSignificanceFloor(bad) {
			t.Errorf("%q should be invalid", bad)
		}
	}
}
