package output

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

func mkAcc(repo, title, bullet string, conf float64, refs []string, start, end time.Time, nCommits int) model.Accomplishment {
	contribs := make([]model.Contribution, nCommits)
	for i := range contribs {
		contribs[i] = model.Contribution{Repo: repo}
	}
	return model.Accomplishment{
		Cluster: model.Cluster{
			Name:          repo,
			Repos:         []string{repo},
			StartDate:     start,
			EndDate:       end,
			Contributions: contribs,
		},
		Title:        title,
		StarBullet:   bullet,
		Confidence:   conf,
		EvidenceRefs: refs,
	}
}

func TestRender_HeaderWithDateRangeAndGenerated(t *testing.T) {
	r := MarkdownReport{
		GeneratedAt: time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mkAcc("/code/a", "T1", "B1", 0.8, []string{"aaa1"},
				time.Date(2025, 1, 15, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC),
				5),
			mkAcc("/code/b", "T2", "B2", 0.6, nil,
				time.Date(2024, 11, 1, 0, 0, 0, 0, time.UTC),
				time.Date(2025, 12, 31, 0, 0, 0, 0, time.UTC),
				3),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	wants := []string{
		"# Engineering accomplishments",
		"*Generated 2026-05-28, covering 2024-11-01 to 2025-12-31*",
		"## a (2025-01-15 – 2025-06-01)",
		"### T1",
		"B1",
		"**Evidence:** 5 commits, refs: aaa1 — confidence 80%",
		"## b (2024-11-01 – 2025-12-31)",
		"### T2",
		"B2",
		"**Evidence:** 3 commits — confidence 60%",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output missing %q\n--- output ---\n%s", w, out)
		}
	}
}

func TestRender_SingleDayRangeCollapses(t *testing.T) {
	d := time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC)
	r := MarkdownReport{
		GeneratedAt:     d,
		Accomplishments: []model.Accomplishment{mkAcc("/code/x", "T", "B", 0.5, nil, d, d, 1)},
	}
	var buf bytes.Buffer
	_ = r.Render(&buf)
	if !strings.Contains(buf.String(), "## x (2026-05-28)") {
		t.Errorf("single-day range should not show duplicate date: %s", buf.String())
	}
	if !strings.Contains(buf.String(), "**Evidence:** 1 commit ") {
		t.Errorf("singular 'commit' not pluralized correctly: %s", buf.String())
	}
}

func TestRender_NoAccomplishments(t *testing.T) {
	r := MarkdownReport{GeneratedAt: time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC)}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "# Engineering accomplishments") {
		t.Errorf("header missing")
	}
	if strings.Contains(out, "covering") {
		t.Errorf("empty report should not claim a date range")
	}
}

func TestRender_MissingTitleFallsBackGracefully(t *testing.T) {
	d := time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC)
	r := MarkdownReport{
		GeneratedAt:     d,
		Accomplishments: []model.Accomplishment{mkAcc("/code/x", "", "B", 0.5, nil, d, d, 1)},
	}
	var buf bytes.Buffer
	_ = r.Render(&buf)
	if !strings.Contains(buf.String(), "### (untitled accomplishment)") {
		t.Errorf("missing title should fall back to placeholder: %s", buf.String())
	}
}

func TestRender_MultiRepoClusterShowsSpannedRepos(t *testing.T) {
	d := time.Date(2026, 5, 28, 0, 0, 0, 0, time.UTC)
	a := mkAcc("/code/x", "T", "B", 0.5, nil, d, d, 2)
	a.Cluster.Repos = []string{"/code/x", "/code/y"}
	r := MarkdownReport{GeneratedAt: d, Accomplishments: []model.Accomplishment{a}}
	var buf bytes.Buffer
	_ = r.Render(&buf)
	out := buf.String()
	if !strings.Contains(out, "## Cross-repo") {
		t.Errorf("multi-repo header missing: %s", out)
	}
	if !strings.Contains(out, "**Spanned repos:** x, y") {
		t.Errorf("spanned repos line missing: %s", out)
	}
}
