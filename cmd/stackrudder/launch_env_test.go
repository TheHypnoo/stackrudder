package main

import (
	"slices"
	"testing"
)

// The client reads the first of two values, so the one StackRudder sets must be the only one.
func TestLaterValuesReplaceEarlierOnes(t *testing.T) {
	got := lastWins([]string{"CODEX_HOME=/u/.codex", "PATH=/bin", "HOME=/u", "CODEX_HOME=/u/.stackrudder/codex", "PATH=/own:/bin", "EMPTY="})
	want := []string{"HOME=/u", "CODEX_HOME=/u/.stackrudder/codex", "PATH=/own:/bin", "EMPTY="}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
