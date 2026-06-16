package llm

import (
	"regexp"
	"strings"

	"github.com/odebodeopeyemi/gitbrag/internal/model"
)

// Sanitize tightens an LLM-returned bullet list against the real commit set
// for a repo. The LLM consistently does three things wrong that no prompt
// change fully prevents: it fabricates SHAs, it pads single-commit themes
// with multiple re-phrasings of the same commit, and it occasionally emits
// markdown headers inside the narrative even when told not to. We fix each
// here so the rendered report is grounded in actual commits.
//
// Matching is short-prefix containment: the LLM emits 8-char SHAs and we
// compare against the leading bytes of each full Contribution.SHA.
func Sanitize(bullets []AccomplishmentBullet, contribs []model.Contribution) []AccomplishmentBullet {
	known := knownSHAs(contribs)
	out := make([]AccomplishmentBullet, 0, len(bullets))
	for _, b := range bullets {
		b.Narrative = stripLeadingHeaders(b.Narrative)
		b.KeyWork = filterKeyWorkSHAs(b.KeyWork, known)
		b.KeyWork = collapseSingleSHA(b.KeyWork)
		b.EvidenceRefs = keepKnownSHAs(b.EvidenceRefs, known)
		b = backstopSignificance(b, len(contribs))
		out = append(out, b)
	}
	return out
}

// Significance tiers, most-to-least brag-worthy. Filtering compares against
// these via significanceRank.
const (
	SigHeadline = "headline"
	SigNotable  = "notable"
	SigRoutine  = "routine"
)

// significanceRank maps a tier to an ordinal (headline=3, notable=2,
// routine=1). An unknown or empty tag ranks as notable (2): we fail OPEN
// toward visibility so a malformed/missing tag never silently hides real work
// under the default floor.
func significanceRank(tier string) int {
	switch tier {
	case SigHeadline:
		return 3
	case SigRoutine:
		return 1
	default: // SigNotable, "", or anything unexpected
		return 2
	}
}

// ValidSignificanceFloor reports whether s is an accepted --min-significance
// value. Used for CLI flag validation.
func ValidSignificanceFloor(s string) bool {
	switch s {
	case SigHeadline, SigNotable, SigRoutine:
		return true
	default:
		return false
	}
}

// FilterBySignificance keeps bullets at or above floor (one of headline/
// notable/routine) and returns the kept slice plus the count hidden. Order is
// preserved. The CLI resolves --include-routine into floor="routine" before
// calling, so this function stays a pure tier comparison.
func FilterBySignificance(bullets []AccomplishmentBullet, floor string) ([]AccomplishmentBullet, int) {
	min := significanceRank(floor)
	kept := make([]AccomplishmentBullet, 0, len(bullets))
	hidden := 0
	for _, b := range bullets {
		if significanceRank(b.Significance) >= min {
			kept = append(kept, b)
		} else {
			hidden++
		}
	}
	return kept, hidden
}

// scaffoldingRe matches titles/narratives describing pure repo bring-up.
var scaffoldingRe = regexp.MustCompile(`(?i)\b(initial (commit|setup|project setup|implementation)|project (setup|scaffold(ing)?|structure)|scaffold(ing)?|boilerplate|bootstrap(ped|ping)?|repo(sitory)? setup|first commit|foundational (codebase|structure|framework))\b`)

// singleCommitRoutineFloor is the commit count at or below which a non-headline
// theme is treated as routine by the deterministic backstop. A theme backed by
// a single commit is almost always plumbing — one endpoint, one report, one
// fix, one proto bump. If the LLM was confident enough to call it headline we
// respect that; otherwise a one-commit theme is routine.
const singleCommitRoutineFloor = 1

// backstopSignificance is a deterministic guard behind the LLM's significance
// judgment. The weak default model (gpt-4o-mini) almost never tags its own
// work "routine", so without this every thin repo would survive the default
// filter. The backstop only ever DEMOTES toward routine — it never promotes —
// so it can't override a confident, correct headline.
//
// Two rules, both conservative:
//  1. A theme backed by ≤singleCommitRoutineFloor commits that the model did
//     NOT call headline is routine. One commit of work is not an interview
//     story unless the model is confident it's a flagship.
//  2. Scaffolding/bring-up language (any commit count == 1) forces routine,
//     as defense-in-depth for the same case when the model over-rates it.
func backstopSignificance(b AccomplishmentBullet, contribCount int) AccomplishmentBullet {
	// Scaffolding / project bring-up is never a real headline, even when the
	// model insists. This check runs BEFORE the headline exemption so an
	// over-rated "initial implementation" can't escape.
	if contribCount == 1 && (scaffoldingRe.MatchString(b.Title) || scaffoldingRe.MatchString(b.Narrative)) {
		b.Significance = SigRoutine
		return b
	}
	if b.Significance == SigHeadline {
		return b // respect a confident, substantive headline
	}
	if contribCount > 0 && contribCount <= singleCommitRoutineFloor {
		b.Significance = SigRoutine
	}
	return b
}

// knownSHAs builds a set of the short-form SHAs we accept as real. We accept
// both 8-char and 7-char prefixes since the LLM has been seen emitting either.
func knownSHAs(contribs []model.Contribution) map[string]struct{} {
	set := make(map[string]struct{}, len(contribs)*2)
	for _, c := range contribs {
		if len(c.SHA) >= 8 {
			set[c.SHA[:8]] = struct{}{}
		}
		if len(c.SHA) >= 7 {
			set[c.SHA[:7]] = struct{}{}
		}
	}
	return set
}

// shaInParens matches a trailing SHA citation like "(ab15b38a)" at the end
// of a key_work bullet. We require hex-only content of length 7-12 inside.
var shaInParens = regexp.MustCompile(`\(([0-9a-f]{7,12})\)\s*$`)

// filterKeyWorkSHAs walks each bullet's trailing-SHA citation and, if the
// SHA is not in the known set, strips just the citation (keeping the
// descriptive text). The bullet itself stays; we just refuse to assert
// provenance we can't verify.
func filterKeyWorkSHAs(bullets []string, known map[string]struct{}) []string {
	if len(bullets) == 0 {
		return bullets
	}
	out := make([]string, 0, len(bullets))
	for _, raw := range bullets {
		b := strings.TrimSpace(raw)
		if b == "" {
			continue
		}
		m := shaInParens.FindStringSubmatchIndex(b)
		if m != nil {
			cited := b[m[2]:m[3]]
			if _, ok := known[cited]; !ok {
				b = strings.TrimRightFunc(b[:m[0]], func(r rune) bool {
					return r == ' ' || r == '\t'
				})
			}
		}
		out = append(out, b)
	}
	return out
}

// collapseSingleSHA collapses a bullet list into one entry when every bullet
// that has a trailing-SHA citation cites the same single SHA. This is the
// pattern we see on single-commit repos: ten bullets all citing e6dd9009,
// each a rephrasing of "initial commit". When that happens, the first
// bullet is the descriptive one; the rest are padding.
func collapseSingleSHA(bullets []string) []string {
	if len(bullets) < 2 {
		return bullets
	}
	var seen string
	for _, b := range bullets {
		m := shaInParens.FindStringSubmatch(strings.TrimSpace(b))
		if m == nil {
			return bullets
		}
		if seen == "" {
			seen = m[1]
			continue
		}
		if m[1] != seen {
			return bullets
		}
	}
	return bullets[:1]
}

// keepKnownSHAs returns only the SHAs that appear in the known set, in
// original order. Used to scrub fabricated SHAs from EvidenceRefs.
func keepKnownSHAs(refs []string, known map[string]struct{}) []string {
	if len(refs) == 0 {
		return refs
	}
	out := make([]string, 0, len(refs))
	for _, r := range refs {
		r = strings.TrimSpace(r)
		if r == "" {
			continue
		}
		if _, ok := known[r]; ok {
			out = append(out, r)
		}
	}
	return out
}

// leadingHeader matches any markdown header (h1-h4) that appears as the
// very first non-blank line of the narrative — the LLM occasionally emits
// "### Key Work:" or "## Implementation" inline, which then double-renders
// next to the canonical "**Key work:**" section. We strip any contiguous
// run of such header lines from the start.
var leadingHeader = regexp.MustCompile(`(?m)^\s*#{1,4}\s+.*\n?`)

// stripLeadingHeaders removes any markdown headers at the very beginning
// of the text. Headers later in the body are left alone (they might be
// genuinely useful in a long narrative — though the prompt asks for none).
func stripLeadingHeaders(s string) string {
	trimmed := strings.TrimLeft(s, " \t\n\r")
	for {
		loc := leadingHeader.FindStringIndex(trimmed)
		if loc == nil || loc[0] != 0 {
			break
		}
		trimmed = strings.TrimLeft(trimmed[loc[1]:], " \t\n\r")
	}
	return trimmed
}
