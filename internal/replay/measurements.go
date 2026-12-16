package replay

// Measurements are trial-level observations, never inferred from event counts.
type Measurements struct {
	ElapsedMS     *uint32 `json:"elapsed_ms"`
	Retries       *uint32 `json:"retries"`
	Interventions *uint32 `json:"interventions"`
	Workers       *uint32 `json:"workers"`
	ToolCalls     *uint32 `json:"tool_calls"`
	Accepted      *bool   `json:"accepted"`
	Regressions   *uint32 `json:"regressions"`
	ExtraEdits    *uint32 `json:"extra_edits"`
	CachedInput   *uint32 `json:"cached_input_tokens"`
	UncachedInput *uint32 `json:"uncached_input_tokens"`
	Output        *uint32 `json:"output_tokens"`
	Reasoning     *uint32 `json:"reasoning_tokens"`
}

type MeasurementReport struct {
	Quality string `json:"quality"`
	Measurements
	TotalTokens *uint64 `json:"total_tokens"`
}

func (m Measurements) report() MeasurementReport {
	r := MeasurementReport{Measurements: m}
	switch {
	case (m.Accepted != nil && !*m.Accepted) || (m.Regressions != nil && *m.Regressions > 0):
		r.Quality = "failed"
	case m.Accepted != nil && m.Regressions != nil:
		r.Quality = "passed"
	default:
		r.Quality = "unknown"
	}
	if m.CachedInput != nil && m.UncachedInput != nil && m.Output != nil {
		total := uint64(*m.CachedInput) + uint64(*m.UncachedInput) + uint64(*m.Output)
		r.TotalTokens = &total
	}
	return r
}

// Delta is StackRudder minus the named baseline, not a savings estimate.
type Delta struct {
	ElapsedMS     *int64 `json:"elapsed_ms"`
	Retries       *int64 `json:"retries"`
	Interventions *int64 `json:"interventions"`
	Workers       *int64 `json:"workers"`
	ToolCalls     *int64 `json:"tool_calls"`
	ExtraEdits    *int64 `json:"extra_edits"`
	Regressions   *int64 `json:"regressions"`
	TotalTokens   *int64 `json:"total_tokens"`
}

func difference[T uint32 | uint64](a, b *T) *int64 {
	if a == nil || b == nil {
		return nil
	}
	// Even a total of three maximum uint32 counters fits in int64.
	d := int64(*a) - int64(*b)
	return &d
}

func (r MeasurementReport) against(b MeasurementReport) Delta {
	return Delta{
		ElapsedMS:     difference(r.ElapsedMS, b.ElapsedMS),
		Retries:       difference(r.Retries, b.Retries),
		Interventions: difference(r.Interventions, b.Interventions),
		Workers:       difference(r.Workers, b.Workers),
		ToolCalls:     difference(r.ToolCalls, b.ToolCalls),
		ExtraEdits:    difference(r.ExtraEdits, b.ExtraEdits),
		Regressions:   difference(r.Regressions, b.Regressions),
		TotalTokens:   difference(r.TotalTokens, b.TotalTokens),
	}
}
