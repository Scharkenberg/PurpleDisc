package engine

// The values a setting offers, the same in every host and in this order: hosts show them, the
// engine takes them.

// choices are the offered values by name.
var choices = map[string][]float64{
	"sleep":     {0, 5, 10, 20, 30, 45, 60, -1},     // minutes; 0 off, -1 end of track
	"speed":     {0.5, 0.75, 1, 1.25, 1.5, 1.75, 2}, // episode speeds (Windows' set: no host rule from Deezer's app was found)
	"smart":     {0, 50, 100, 250, 500},             // Smart download counts; 0 off
	"crossfade": {0, 3000, 6000, 12000},             // milliseconds; 0 off
}

// Choices is the values setting name offers ("sleep", "speed", "smart", "crossfade"), nil for
// an unknown name. The caller gets its own copy.
func Choices(name string) []float64 {
	c, ok := choices[name]
	if !ok {
		return nil
	}
	return append([]float64(nil), c...)
}

// SleepChoice is the sleep choice a running timer shows as: 0 none, -1 end of track, else the
// smallest offered minutes that still hold what remains.
func SleepChoice() float64 {
	switch {
	case !SleepActive():
		return 0
	case SleepEndOfTrack():
		return -1
	}
	left := float64(SleepRemainingMS()) / 60000
	for _, m := range choices["sleep"] {
		if m > 0 && m >= left {
			return m
		}
	}
	return 60
}
