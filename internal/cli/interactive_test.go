package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mkInteractiveAcc(title, bullet string) model.Accomplishment {
	return model.Accomplishment{Title: title, ResumeBullet: bullet}
}

func noopRegenerate(a model.Accomplishment, feedback string) (model.Accomplishment, error) {
	return a, nil
}

func TestReviewInteractively_Empty(t *testing.T) {
	got, err := reviewInteractively(strings.NewReader(""), &bytes.Buffer{}, nil, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got != nil {
		t.Errorf("expected nil for empty input, got %v", got)
	}
}

func TestReviewInteractively_AcceptAll(t *testing.T) {
	accs := []model.Accomplishment{
		mkInteractiveAcc("A", "bullet A"),
		mkInteractiveAcc("B", "bullet B"),
	}
	in := strings.NewReader("\n\n") // Enter = accept, for both
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 accepted, got %d", len(got))
	}
}

func TestReviewInteractively_ExplicitAccept(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("A", "bullet A")}
	got, err := reviewInteractively(strings.NewReader("a\n"), &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 accepted, got %d", len(got))
	}
}

func TestReviewInteractively_Reject(t *testing.T) {
	accs := []model.Accomplishment{
		mkInteractiveAcc("A", "bullet A"),
		mkInteractiveAcc("B", "bullet B"),
	}
	in := strings.NewReader("r\na\n") // reject A, accept B
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Title != "B" {
		t.Fatalf("expected only B to survive, got %v", got)
	}
}

func TestReviewInteractively_RejectAll(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("A", "bullet A")}
	got, err := reviewInteractively(strings.NewReader("r\n"), &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("expected empty result, got %v", got)
	}
}

func TestReviewInteractively_SkipRemainingAcceptsRest(t *testing.T) {
	accs := []model.Accomplishment{
		mkInteractiveAcc("A", "bullet A"),
		mkInteractiveAcc("B", "bullet B"),
		mkInteractiveAcc("C", "bullet C"),
	}
	in := strings.NewReader("r\ns\n") // reject A, then skip-rest (B, C kept as-is)
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0].Title != "B" || got[1].Title != "C" {
		t.Fatalf("expected [B, C], got %v", got)
	}
}

func TestReviewInteractively_EditTitleAndBullet(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("Old Title", "old bullet")}
	// e -> edit; "New Title" for title; "new bullet" for resume bullet; then accept
	in := strings.NewReader("e\nNew Title\nnew bullet\na\n")
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 result, got %d", len(got))
	}
	if got[0].Title != "New Title" || got[0].ResumeBullet != "new bullet" {
		t.Errorf("got title=%q bullet=%q", got[0].Title, got[0].ResumeBullet)
	}
}

func TestReviewInteractively_EditBlankKeepsOriginal(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("Original", "original bullet")}
	// e -> edit; blank for both fields; then accept
	in := strings.NewReader("e\n\n\na\n")
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[0].Title != "Original" || got[0].ResumeBullet != "original bullet" {
		t.Errorf("expected unchanged, got title=%q bullet=%q", got[0].Title, got[0].ResumeBullet)
	}
}

func TestReviewInteractively_FeedbackRegenerates(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("Old", "old bullet")}
	regenerate := func(a model.Accomplishment, feedback string) (model.Accomplishment, error) {
		if feedback != "make it better" {
			t.Errorf("unexpected feedback: %q", feedback)
		}
		return mkInteractiveAcc("Regenerated", "regenerated bullet"), nil
	}
	// f -> feedback; "make it better"; then accept the regenerated version
	in := strings.NewReader("f\nmake it better\na\n")
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, regenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[0].Title != "Regenerated" {
		t.Errorf("expected regenerated title, got %q", got[0].Title)
	}
}

func TestReviewInteractively_FeedbackErrorKeepsPrevious(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("Original", "original bullet")}
	regenerate := func(a model.Accomplishment, feedback string) (model.Accomplishment, error) {
		return model.Accomplishment{}, errors.New("llm call failed")
	}
	// f -> feedback; "fix this"; regenerate fails; then accept the (unchanged) original
	in := strings.NewReader("f\nfix this\na\n")
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, regenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got[0].Title != "Original" {
		t.Errorf("expected original preserved on regenerate failure, got %q", got[0].Title)
	}
}

func TestReviewInteractively_FeedbackEmptyReprompts(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("A", "bullet A")}
	in := strings.NewReader("f\n\na\n") // f, blank feedback (re-prompt), then accept
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 || got[0].Title != "A" {
		t.Fatalf("expected unchanged A accepted, got %v", got)
	}
}

func TestReviewInteractively_UnrecognizedReprompts(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("A", "bullet A")}
	in := strings.NewReader("xyz\na\n") // unrecognized, then accept
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 1 {
		t.Fatalf("expected 1 accepted after reprompt, got %d", len(got))
	}
}

func TestReviewInteractively_EOFAcceptsRest(t *testing.T) {
	accs := []model.Accomplishment{
		mkInteractiveAcc("A", "bullet A"),
		mkInteractiveAcc("B", "bullet B"),
	}
	in := strings.NewReader("") // immediate EOF
	got, err := reviewInteractively(in, &bytes.Buffer{}, accs, noopRegenerate)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected EOF to accept all remaining, got %d", len(got))
	}
}

func TestReviewInteractively_PrintsPromptsAndTitles(t *testing.T) {
	accs := []model.Accomplishment{mkInteractiveAcc("My Theme", "My bullet")}
	var out bytes.Buffer
	reviewInteractively(strings.NewReader("a\n"), &out, accs, noopRegenerate)
	s := out.String()
	if !strings.Contains(s, "My Theme") || !strings.Contains(s, "My bullet") {
		t.Errorf("expected title and bullet in output, got: %q", s)
	}
}
