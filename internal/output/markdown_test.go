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
		ResumeBullet: bullet,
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
		"## a (2025-01-15 – 2025-06-01, 5 commits surveyed)",
		"### T1",
		"**Resume bullet:** B1",
		"**Evidence:** aaa1 — confidence 80%",
		"## b (2024-11-01 – 2025-12-31, 3 commits surveyed)",
		"### T2",
		"**Resume bullet:** B2",
		"**Evidence:** (none cited) — confidence 60%",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output missing %q\n--- output ---\n%s", w, out)
		}
	}
}

func TestRender_MultipleBulletsShareOneRepoHeader(t *testing.T) {
	d1 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2025, 6, 30, 0, 0, 0, 0, time.UTC)
	cluster := model.Cluster{
		Name:          "/code/svc",
		Repos:         []string{"/code/svc"},
		StartDate:     d1,
		EndDate:       d2,
		Contributions: make([]model.Contribution, 42),
	}
	mk := func(title, bullet string, refs []string, conf float64) model.Accomplishment {
		return model.Accomplishment{
			Cluster:      cluster,
			Title:        title,
			ResumeBullet: bullet,
			Confidence:   conf,
			EvidenceRefs: refs,
		}
	}
	r := MarkdownReport{
		GeneratedAt: time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC),
		Accomplishments: []model.Accomplishment{
			mk("Theme A", "Built feature A ...", []string{"aaa1"}, 0.9),
			mk("Theme B", "Migrated B to ...", []string{"bbb2", "bbb3"}, 0.7),
			mk("Theme C", "Hardened C ...", []string{"ccc4"}, 0.6),
		},
	}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	if n := strings.Count(out, "## svc "); n != 1 {
		t.Errorf("want exactly one '## svc' header, got %d\n%s", n, out)
	}
	for _, sub := range []string{"### Theme A", "### Theme B", "### Theme C"} {
		if !strings.Contains(out, sub) {
			t.Errorf("missing %q\n%s", sub, out)
		}
	}
	if !strings.Contains(out, "42 commits surveyed") {
		t.Errorf("section header missing commit count: %s", out)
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
	if !strings.Contains(buf.String(), "## x (2026-05-28, 1 commits surveyed)") {
		t.Errorf("single-day range should not show duplicate date: %s", buf.String())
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
	if !strings.Contains(buf.String(), "### (untitled theme)") {
		t.Errorf("missing title should fall back to placeholder: %s", buf.String())
	}
}

func TestRender_DetailedFieldsAllSurface(t *testing.T) {
	d := time.Date(2026, 5, 29, 0, 0, 0, 0, time.UTC)
	contribs := make([]model.Contribution, 30)
	a := model.Accomplishment{
		Cluster: model.Cluster{
			Name:          "/code/svc",
			Repos:         []string{"/code/svc"},
			StartDate:     d.AddDate(0, -6, 0),
			EndDate:       d,
			Contributions: contribs,
		},
		Title:        "Built commission pipeline",
		Narrative:    "Repo had no automated commission processing.\n\nDesigned a cron-based pipeline that pulls pending records.",
		KeyWork:      []string{"Set up cron scheduler (aaa111)", "Built calculator (bbb222)", ""},
		Impact:       "Processed 5,680 commission records automatically.",
		FileAreas:    []string{"crons/", "queue/", "repository/"},
		ResumeBullet: "Designed a cron-based commission pipeline that automated 5,680+ records.",
		EvidenceRefs: []string{"aaa111", "bbb222", "ccc333"},
		Confidence:   0.9,
	}
	r := MarkdownReport{GeneratedAt: d, Accomplishments: []model.Accomplishment{a}}
	var buf bytes.Buffer
	if err := r.Render(&buf); err != nil {
		t.Fatalf("Render: %v", err)
	}
	out := buf.String()
	wants := []string{
		"### Built commission pipeline",
		"Repo had no automated commission processing.",
		"Designed a cron-based pipeline that pulls pending records.",
		"**Key work:**",
		"- Set up cron scheduler (aaa111)",
		"- Built calculator (bbb222)",
		"**Impact:** Processed 5,680 commission records automatically.",
		"**File areas:** crons/, queue/, repository/",
		"**Resume bullet:** Designed a cron-based commission pipeline that automated 5,680+ records.",
		"**Evidence:** aaa111, bbb222, ccc333 — confidence 90%",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("output missing %q\n--- output ---\n%s", w, out)
		}
	}
	// Empty key_work entries must be skipped, not rendered as "- ".
	if strings.Contains(out, "- \n") {
		t.Errorf("empty key_work entry leaked into output: %s", out)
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
