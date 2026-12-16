package replay_test

import (
	"testing"

	"github.com/TheHypnoo/stackrudder/internal/replay"
)

func count(n uint32) *uint32 { return &n }

func TestUsageCountsDisjointBucketsOnce(t *testing.T) {
	trials := trio()
	trials[0].Measurements = &replay.Measurements{CachedInput: count(100), UncachedInput: count(40), Output: count(25), Reasoning: count(10)}
	trials[1].Measurements = &replay.Measurements{CachedInput: count(0), Output: count(25)}
	got, err := replay.Compare(trials)
	if err != nil {
		t.Fatal(err)
	}
	native := got.Measurements["native"]
	partial := got.Measurements["gentle_ai"]
	if native.TotalTokens == nil || *native.TotalTokens != 165 || partial.TotalTokens != nil || partial.CachedInput == nil || *partial.CachedInput != 0 || partial.UncachedInput != nil || len(got.Measurements) != 2 {
		t.Fatalf("unexpected measurements: %+v", got.Measurements)
	}
}

func TestImpossibleReasoningRejectsWholeComparison(t *testing.T) {
	trials := trio()
	trials[2].Measurements = &replay.Measurements{Output: count(9), Reasoning: count(10)}
	if got, err := replay.Compare(trials); err == nil || got.Reports != nil {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestQualityNeedsAcceptanceAndRegressionEvidence(t *testing.T) {
	trials := trio()
	passed := true
	trials[0].Measurements = &replay.Measurements{Accepted: &passed, Regressions: count(0), ExtraEdits: count(1)}
	trials[1].Measurements = &replay.Measurements{Accepted: &passed}
	trials[2].Measurements = &replay.Measurements{Accepted: &passed, Regressions: count(1)}
	got, err := replay.Compare(trials)
	if err != nil {
		t.Fatal(err)
	}
	for client, want := range map[string]string{"native": "passed", "gentle_ai": "unknown", "stackrudder": "failed"} {
		if q := got.Measurements[client].Quality; q != want {
			t.Errorf("%s: %s, want %s", client, q, want)
		}
	}
}

func TestDeltasCompareStackRudderToEachBaseline(t *testing.T) {
	trials := trio()
	trials[0].Measurements = &replay.Measurements{ElapsedMS: count(900), Retries: count(1), CachedInput: count(0), UncachedInput: count(400), Output: count(100)}
	trials[1].Measurements = &replay.Measurements{ElapsedMS: count(500), Retries: count(0)}
	trials[2].Measurements = &replay.Measurements{ElapsedMS: count(600), Retries: count(0), CachedInput: count(200), UncachedInput: count(200), Output: count(50)}
	got, err := replay.Compare(trials)
	if err != nil {
		t.Fatal(err)
	}
	n, g := got.Deltas["native"], got.Deltas["gentle_ai"]
	if len(got.Deltas) != 2 || n.ElapsedMS == nil || *n.ElapsedMS != -300 || n.Retries == nil || *n.Retries != -1 || n.TotalTokens == nil || *n.TotalTokens != -50 || g.ElapsedMS == nil || *g.ElapsedMS != 100 || g.Retries == nil || *g.Retries != 0 || g.TotalTokens != nil {
		t.Fatalf("bad deltas %+v", got.Deltas)
	}
}
