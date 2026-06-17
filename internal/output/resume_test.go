package output

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mkSigAcc(title, bullet, significance string, end time.Time) model.Accomplishment {
	a := mkAcc("/code/x", title, bullet, 0.8, nil, end, end, 1)
	a.Significance = significance
	return a
}

func TestResumeReport_HeaderAndDate(t *testing.T) {
	r := ResumeReport{GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC)}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "# Resume bullets") {
		t.Error("missing header")
	}
	if !strings.Contains(out, "*Generated 2026-06-16*") {
		t.Error("missing generated date")
	}
}

func TestResumeReport_OnlyBulletsFlatList(t *testing.T) {
	r := ResumeReport{
		GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkSigAcc("T1", "Built the affiliate API.", "notable", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)),
			mkSigAcc("T2", "Migrated to gRPC.", "headline", time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "- Built the affiliate API.") {
		t.Error("missing first bullet")
	}
	if !strings.Contains(out, "- Migrated to gRPC.") {
		t.Error("missing second bullet")
	}
	if strings.Contains(out, "##") || strings.Contains(out, "###") {
		t.Error("resume output should be a flat list, no section headers")
	}
}

func TestResumeReport_HeadlineFirst(t *testing.T) {
	r := ResumeReport{
		GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkSigAcc("Notable theme", "Notable bullet.", "notable", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)),
			mkSigAcc("Headline theme", "Headline bullet.", "headline", time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	headlineIdx := strings.Index(out, "Headline bullet.")
	notableIdx := strings.Index(out, "Notable bullet.")
	if headlineIdx == -1 || notableIdx == -1 {
		t.Fatal("missing expected bullets")
	}
	if headlineIdx > notableIdx {
		t.Error("expected headline bullet to appear before notable bullet despite earlier date")
	}
}

func TestResumeReport_SkipsEmptyBullets(t *testing.T) {
	r := ResumeReport{
		GeneratedAt: time.Date(2026, 6, 16, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkSigAcc("T1", "", "notable", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)),
			mkSigAcc("T2", "Real bullet.", "notable", time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	bulletCount := 0
	for _, l := range lines {
		if strings.HasPrefix(l, "- ") {
			bulletCount++
		}
	}
	if bulletCount != 1 {
		t.Errorf("expected 1 bullet (empty one skipped), got %d", bulletCount)
	}
}
