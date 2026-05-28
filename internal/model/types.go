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

// Accomplishment is the LLM-synthesized output for a single Cluster:
// a STAR-format bullet plus the evidence used to back it up.
type Accomplishment struct {
	Cluster      Cluster
	Title        string
	StarBullet   string
	Confidence   float64
	EvidenceRefs []string
}
