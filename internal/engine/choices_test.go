package engine

import (
	"slices"
	"testing"
)

// Every host offers the engine's values; an unknown setting has none, and a copy is the caller's.
func TestChoices(t *testing.T) {
	if got := Choices("sleep"); !slices.Equal(got, []float64{0, 5, 10, 20, 30, 45, 60, -1}) {
		t.Fatalf("sleep %v", got)
	}
	Choices("speed")[0] = 9
	if Choices("speed")[0] != 0.5 || Choices("nope") != nil {
		t.Fatal("choices shared or invented")
	}
	if SleepChoice() != 0 {
		t.Fatal("no timer, yet a choice")
	}
}
