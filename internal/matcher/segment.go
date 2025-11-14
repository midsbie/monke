package matcher

import "strings"

// SegmentPrefixMatcher implements ordered, per-path-segment prefix matching.
// It is case-insensitive and allows the last token to match the filename basename (without
// extension).
type SegmentPrefixMatcher struct{}

// Match attempts to match a slash-separated query already split into tokens against a
// slash-separated path. Each token must match the start of some subsequent segment in
// order. Returns a score for ranking and whether it matched.
func (SegmentPrefixMatcher) Match(path string, tokens []string) (int, bool) {
	if len(tokens) == 0 {
		return 0, false
	}

	// Normalize inputs: lower-cased tokens and path.
	p := strings.ToLower(path)
	toks := make([]string, 0, len(tokens))
	for _, t := range tokens {
		t = strings.TrimSpace(strings.ToLower(t))
		if t != "" {
			toks = append(toks, t)
		}
	}
	if len(toks) == 0 {
		return 0, false
	}

	segs := strings.Split(p, "/")
	if len(segs) == 0 {
		return 0, false
	}

	segIdx := 0
	skippedTotal := 0
	consecutive := true
	matchedLastInBase := false
	matchedAnyInFile := false

	for i, tok := range toks {
		found := false
		// Search forward for a segment that matches this token
		for j := segIdx; j < len(segs); j++ {
			s := segs[j]
			if strings.HasPrefix(s, tok) {
				skipped := j - segIdx
				skippedTotal += skipped
				if skipped > 0 {
					consecutive = false
				}

				if j == len(segs)-1 {
					matchedAnyInFile = true

					if i == len(toks)-1 {
						matchedLastInBase = true
					}
				}

				segIdx = j + 1
				found = true
				break
			}
		}

		if !found {
			return 0, false
		}
	}

	// Compute a simple score favoring filename matches, fewer skips, longer last token, and
	// consecutiveness.
	score := 0
	// Base points per matched token
	score += len(toks) * 100
	// Penalize skipped segments
	score -= skippedTotal * 10

	// Consecutive segments bonus
	if consecutive {
		score += 30
	}

	// Matching the filename (any token landing on last segment) gets a boost
	if matchedAnyInFile {
		score += 20
	}

	// Last token matching the basename is the strongest signal
	if matchedLastInBase {
		score += 60
	}

	// Reward longer last-token prefixes
	lastTok := toks[len(toks)-1]
	if l := len(lastTok) * 2; l < 20 {
		score += l
	} else {
		score += 20
	}

	return score, true
}

// TokenizeSlashQuery splits a query on '/', trims empties and lowercases tokens.
func TokenizeSlashQuery(q string) []string {
	q = strings.ToLower(strings.TrimSpace(q))
	parts := strings.Split(q, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}
