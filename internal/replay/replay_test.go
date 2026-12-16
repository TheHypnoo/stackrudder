package replay_test

import (
	"github.com/TheHypnoo/stackrudder/internal/replay"
	"slices"
	"testing"
)

func TestMatchesByLaunchID(t *testing.T) {
	got, err := replay.Run([]replay.Event{
		{Kind: "launch", ID: "a", Model: "small"},
		{Kind: "launch", ID: "b"},
		{Kind: "response", ID: "b", Model: "medium"},
		{Kind: "response", ID: "a", Model: "large"},
	})
	want := []replay.Result{
		{ID: "a", Requested: "small", Observed: "large", Status: "resolved"},
		{ID: "b", Observed: "medium", Status: "resolved"},
	}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestRepeatedEventsCountOnce(t *testing.T) {
	launch := replay.Event{Kind: "launch", ID: "a", Model: "small"}
	response := replay.Event{Kind: "response", ID: "a", Model: "large"}
	got, err := replay.Run([]replay.Event{response, launch, launch, response})
	want := []replay.Result{{ID: "a", Requested: "small", Observed: "large", Status: "resolved"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestMissingEvidenceStaysUnresolved(t *testing.T) {
	got, err := replay.Run([]replay.Event{{Kind: "launch", ID: "a", Model: "small"}, {Kind: "launch", ID: "b"}, {Kind: "response", ID: "b"}})
	want := []replay.Result{{ID: "a", Requested: "small", Status: "unresolved"}, {ID: "b", Status: "unresolved"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestRejectsAmbiguousEvidence(t *testing.T) {
	for _, events := range [][]replay.Event{
		{{Kind: "launch"}},
		{{Kind: "unknown", ID: "a"}},
		{{Kind: "response", ID: "a", Model: "orphan"}},
		{{Kind: "launch", ID: "a"}, {Kind: "response", ID: "a", Model: "one"}, {Kind: "response", ID: "a", Model: "two"}},
	} {
		if got, err := replay.Run(events); err == nil || got != nil {
			t.Errorf("accepted %+v: %+v", events, got)
		}
	}
}

func TestSummarySeparatesCoverageFromComparability(t *testing.T) {
	rows, err := replay.Run([]replay.Event{
		{Kind: "launch", ID: "a", Model: "small"},
		{Kind: "response", ID: "a", Model: "large"},
		{Kind: "response", ID: "a", Model: "large"},
		{Kind: "launch", ID: "b"},
		{Kind: "response", ID: "b", Model: "large"},
		{Kind: "launch", ID: "c", Model: "small"},
		{Kind: "launch", ID: "d", Model: "small"},
		{Kind: "response", ID: "d", Model: "small"},
	})
	if err != nil {
		t.Fatal(err)
	}
	s := replay.Summarize(rows)
	if s.Launches != 4 || s.Resolved != 3 || s.Unresolved != 1 || s.Comparable != 2 || s.Mismatches != 1 || s.CoveragePercent == nil || *s.CoveragePercent != 75 {
		t.Fatalf("unexpected summary: %+v", s)
	}
}

func TestOriginBelongsToUniqueLaunch(t *testing.T) {
	launch := replay.Event{Kind: "launch", ID: "a", Origin: "host"}
	got, err := replay.Run([]replay.Event{{Kind: "response", ID: "a", Model: "small"}, launch, launch})
	want := []replay.Result{{ID: "a", Origin: "host", Observed: "small", Status: "resolved"}}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestRejectsUnreliableOrigin(t *testing.T) {
	launch := replay.Event{Kind: "launch", ID: "a", Origin: "host"}
	for _, events := range [][]replay.Event{
		{launch, {Kind: "launch", ID: "a", Origin: "native_subagent"}},
		{launch, {Kind: "response", ID: "a", Origin: "host", Model: "small"}},
		{{Kind: "launch", ID: "a", Origin: "guess"}},
	} {
		if rows, err := replay.Run(events); err == nil || rows != nil {
			t.Errorf("accepted %+v", events)
		}
	}
}

func TestOriginBreakdownIncludesUnattributedLaunches(t *testing.T) {
	s := replay.Summarize([]replay.Result{
		{Origin: "host", Requested: "small", Observed: "large"},
		{Origin: "host", Requested: "small"},
		{Origin: "native_subagent", Observed: "large"},
		{Origin: "automatic_review", Requested: "small", Observed: "small"},
		{},
	})
	host := s.ByOrigin["host"]
	if s.Launches != 5 || len(s.ByOrigin) != 4 || host.Launches != 2 || host.Mismatches != 1 || host.CoveragePercent == nil || *host.CoveragePercent != 50 ||
		s.ByOrigin["unknown"].Unresolved != 1 || s.ByOrigin["native_subagent"].Resolved != 1 || s.ByOrigin["native_subagent"].Comparable != 0 || s.ByOrigin["automatic_review"].Comparable != 1 {
		t.Fatalf("unexpected breakdown: %+v", s)
	}
}
