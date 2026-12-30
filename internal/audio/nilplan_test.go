package audio

import "testing"

// A nil plan (a caller that dropped PrepareStream's error) is refused, not a panic.
func TestNilPlanIsRefused(t *testing.T) {
	var p Player
	if err := p.Play(nil, 1000); err == nil {
		t.Fatal("Play(nil) returned no error")
	}
	p.gapless.Store(true)
	p.Preload(nil, 1000)
}
