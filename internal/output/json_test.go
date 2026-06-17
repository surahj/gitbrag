package output

import (
	"bytes"
	"encoding/json"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func TestJSONReport_ValidJSON(t *testing.T) {
	r := JSONReport{
		GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkAcc("/code/a", "T1", "B1", 0.8, []string{"aaa1"},
				time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
				5),
		},
		HiddenThemes: 2,
		HiddenRepos:  []string{"c"},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("output is not valid JSON: %v\n%s", err, buf.String())
	}
	if doc["generated_at"] != "2026-06-16" {
		t.Errorf("unexpected generated_at: %v", doc["generated_at"])
	}
	if doc["start_date"] != "2025-01-15" || doc["end_date"] != "2025-06-01" {
		t.Errorf("unexpected date range: start=%v end=%v", doc["start_date"], doc["end_date"])
	}
	if doc["hidden_themes"] != float64(2) {
		t.Errorf("unexpected hidden_themes: %v", doc["hidden_themes"])
	}
	accs, ok := doc["accomplishments"].([]interface{})
	if !ok || len(accs) != 1 {
		t.Fatalf("expected 1 accomplishment, got %v", doc["accomplishments"])
	}
	first := accs[0].(map[string]interface{})
	if first["title"] != "T1" {
		t.Errorf("unexpected title: %v", first["title"])
	}
	if first["resume_bullet"] != "B1" {
		t.Errorf("unexpected resume_bullet: %v", first["resume_bullet"])
	}
	if first["commit_count"] != float64(5) {
		t.Errorf("unexpected commit_count: %v", first["commit_count"])
	}
	repos, ok := first["repos"].([]interface{})
	if !ok || len(repos) != 1 || repos[0] != "a" {
		t.Errorf("unexpected repos: %v", first["repos"])
	}
}

func TestJSONReport_EmptyOmitsDateRange(t *testing.T) {
	r := JSONReport{GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var doc map[string]interface{}
	if err := json.Unmarshal(buf.Bytes(), &doc); err != nil {
		t.Fatalf("output is not valid JSON: %v", err)
	}
	if _, ok := doc["start_date"]; ok {
		t.Error("expected start_date to be omitted for empty report")
	}
	accs, ok := doc["accomplishments"].([]interface{})
	if !ok || len(accs) != 0 {
		t.Errorf("expected empty accomplishments array, got %v", doc["accomplishments"])
	}
}

func TestJSONReport_NoHiddenFieldsWhenZero(t *testing.T) {
	r := JSONReport{
		GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkAcc("/code/a", "T1", "B1", 0.8, nil,
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC),
				1),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	var doc map[string]interface{}
	json.Unmarshal(buf.Bytes(), &doc)
	if _, ok := doc["hidden_themes"]; ok {
		t.Error("expected hidden_themes to be omitted when zero")
	}
	if _, ok := doc["hidden_repos"]; ok {
		t.Error("expected hidden_repos to be omitted when empty")
	}
}
