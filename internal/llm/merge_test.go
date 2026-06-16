package llm

import (
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mergeAcc(repo string, keyWork []string, evidence []string) model.Accomplishment {
	return model.Accomplishment{
		Title:        "Report Generation for Deposits and Withdrawals",
		KeyWork:      keyWork,
		EvidenceRefs: evidence,
		Cluster: model.Cluster{
			Repos:     []string{"/repos/" + repo},
			StartDate: time.Date(2026, 1, 29, 0, 0, 0, 0, time.UTC),
			EndDate:   time.Date(2026, 1, 29, 0, 0, 0, 0, time.UTC),
		},
	}
}

func TestBuildMergePrompt_ContainsRepoNames(t *testing.T) {
	group := []model.Accomplishment{
		mergeAcc("modempay-service", []string{"Built deposit reporting (abc12345)"}, []string{"abc12345"}),
		mergeAcc("monime-service", []string{"Built deposit reporting (def67890)"}, []string{"def67890"}),
	}
	prompt, err := BuildMergePrompt(group)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	for _, name := range []string{"modempay-service", "monime-service"} {
		if !strings.Contains(prompt, name) {
			t.Errorf("prompt missing repo name %q", name)
		}
	}
}

func TestBuildMergePrompt_ContainsKeyWork(t *testing.T) {
	group := []model.Accomplishment{
		mergeAcc("modempay-service", []string{"Built deposit reporting (abc12345)"}, nil),
	}
	prompt, err := BuildMergePrompt(group)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !strings.Contains(prompt, "Built deposit reporting") {
		t.Errorf("prompt missing key-work bullet")
	}
}

func TestBuildMergePrompt_EmptyGroupError(t *testing.T) {
	_, err := BuildMergePrompt(nil)
	if err == nil {
		t.Fatal("expected error for empty group, got nil")
	}
}

func TestDecodeMerge_Valid(t *testing.T) {
	raw := `{"title":"Cross-Repo Deposit Reporting","narrative":"Para one.\n\nPara two.","resume_bullet":"Rolled out deposit reporting.","impact":""}`
	m, err := DecodeMerge(raw)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if m.Title != "Cross-Repo Deposit Reporting" {
		t.Errorf("unexpected title: %q", m.Title)
	}
	if m.Impact != "" {
		t.Errorf("expected empty impact, got %q", m.Impact)
	}
}

func TestDecodeMerge_Invalid(t *testing.T) {
	if _, err := DecodeMerge("not json"); err == nil {
		t.Fatal("expected error for invalid JSON")
	}
}
