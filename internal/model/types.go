// Package model defines the core data types passed between the discovery,
// extraction, clustering, LLM, and output stages of the gitbrag pipeline.
// See PRD §7.3 for the source-of-truth definitions.
package model

import "time"

// Contribution is a single piece of work by the user in a single repo —
// typically one commit, optionally enriched with its PR metadata from GitHub.
//
// PRNumber is nil when the commit has no associated PR (or when GitHub
// enrichment is off, which is the v0.1 default).
type Contribution struct {
	Repo           string
	SHA            string
	AuthorEmail    string
	Date           time.Time
	Message        string
	FilesChanged   []string
	LinesAdded     int
	LinesRemoved   int
	Branch         string
	CoAuthors      []string // emails from `Co-authored-by:` trailers (PRD §5.3.1)
	PRNumber       *int
	PRTitle        string
	PRDescription  string
	LinkedIssues   []string
	ReviewComments []string
}

// Cluster is a group of Contributions that constitute one coherent project.
// v0.1 produces one Cluster per repo (no cross-repo clustering); the
// clustering stage in v0.3 groups across repos using the signals in PRD §5.4.
type Cluster struct {
	Name          string
	StartDate     time.Time
	EndDate       time.Time
	Repos         []string
	Contributions []Contribution
	SignalsUsed   []string
}

// Accomplishment is the LLM-synthesized output for a single theme within a
// Cluster. The detailed fields (Narrative, KeyWork, Impact, FileAreas) make
// the report self-sufficient as "memory" for the engineer; the ResumeBullet
// is the tight one-liner suitable for downstream summarization or direct
// resume/LinkedIn use.
type Accomplishment struct {
	Cluster      Cluster
	Title        string
	Narrative    string   // 2-4 paragraph description of the work
	KeyWork      []string // notable sub-tasks, each ideally citing a SHA
	Impact       string   // concrete outcome statement, grounded in data
	FileAreas    []string // primary file areas touched
	ResumeBullet string   // tight 1-2 sentence STAR bullet
	EvidenceRefs []string // short commit SHAs backing the theme
	Confidence   float64
	Significance string // "headline" | "notable" | "routine" — drives default report filtering
}
