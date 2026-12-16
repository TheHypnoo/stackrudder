package replay

type Metrics struct {
	Launches        int      `json:"launches"`
	Resolved        int      `json:"resolved"`
	Unresolved      int      `json:"unresolved"`
	CoveragePercent *float64 `json:"coverage_percent"`
	Comparable      int      `json:"comparable"`
	Mismatches      int      `json:"mismatches"`
}

type Summary struct {
	Metrics
	ByOrigin map[string]Metrics `json:"by_origin,omitempty"`
}

func (m *Metrics) add(r Result) {
	m.Launches++
	if r.Observed == "" {
		m.Unresolved++
		return
	}
	m.Resolved++
	if r.Requested != "" {
		m.Comparable++
		if r.Requested != r.Observed {
			m.Mismatches++
		}
	}
}

func (m *Metrics) calculateCoverage() {
	if m.Launches > 0 {
		pct := 100 * float64(m.Resolved) / float64(m.Launches)
		m.CoveragePercent = &pct
	}
}

// Summarize counts each deduplicated launch once globally and once in its group.
func Summarize(rows []Result) Summary {
	var s Summary
	groups := map[string]Metrics{}
	for _, r := range rows {
		s.Metrics.add(r)
		origin := r.Origin
		if origin == "" {
			origin = "unknown"
		}
		group := groups[origin]
		group.add(r)
		groups[origin] = group
	}
	s.Metrics.calculateCoverage()
	// Preserve the original report when no launch supplied attribution.
	if groups["unknown"].Launches == s.Launches {
		return s
	}
	for k, m := range groups {
		m.calculateCoverage()
		groups[k] = m
	}
	s.ByOrigin = groups
	return s
}
