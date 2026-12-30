package engine

import "testing"

func TestQueueNext(t *testing.T) {
	for _, c := range []struct {
		rows          string
		index, repeat int
		preload       bool
		want          int
	}{
		{"...", 0, RepeatOff, false, 1},
		{"...", 2, RepeatOff, false, -1},
		{"...", 2, RepeatAll, false, 0},
		{".u.", 0, RepeatOff, false, 2},
		{".uu", 0, RepeatOff, false, -1},
		{"u.u", 2, RepeatAll, false, 1},
		{"...", 0, RepeatOne, false, 1},
		{"...", 0, RepeatOff, true, 1},
		{"...", 0, RepeatOne, true, -1},
		{"...", 2, RepeatOff, true, -1},
		{"...", 2, RepeatAll, true, 0},
		{".e.", 0, RepeatOff, true, -1},
		{".l.", 0, RepeatOff, true, -1},
		{"l..", 0, RepeatOff, true, -1},
		{".u.", 0, RepeatOff, true, -1},
		{"", 0, RepeatOff, false, -1},
		{"..", 5, RepeatOff, false, -1},
	} {
		if got := QueueNext(c.rows, c.index, c.repeat, c.preload); got != c.want {
			t.Errorf("QueueNext(%q, %d, %d, %v) = %d, want %d", c.rows, c.index, c.repeat, c.preload, got, c.want)
		}
	}
	if PreviousRestarts(2999) || !PreviousRestarts(3000) || GiveUp(2) || !GiveUp(3) {
		t.Error("restart or give-up threshold")
	}
}

// The version moves once per change of a followed field and stays while nothing changes.
func TestSettingsVersion(t *testing.T) {
	a := SettingsVersion()
	if b := SettingsVersion(); b != a {
		t.Fatalf("moved with nothing changed: %d then %d", a, b)
	}
	SetPrivate(!Private())
	defer SetPrivate(!Private())
	if b := SettingsVersion(); b != a+1 {
		t.Fatalf("private session changed: %d then %d", a, b)
	}
	if p := PollSnapshot(); p[PollSettingsVersion] != a+1 {
		t.Fatalf("snapshot's settings version %d", p[PollSettingsVersion])
	}
}

// Previous skips rows Deezer streams nowhere and wraps only with repeat all: from B over an
// unavailable row reaches A, as on every host.
func TestQueuePrev(t *testing.T) {
	for _, c := range []struct {
		rows          string
		index, repeat int
		want          int
	}{
		{".u.", 2, RepeatOff, 0},
		{"u..", 1, RepeatOff, -1},
		{"..u", 0, RepeatOff, -1},
		{"..u", 0, RepeatAll, 1},
		{".", 0, RepeatAll, -1},
		{"", 0, RepeatOff, -1},
		{".e.", 2, RepeatOff, 1},
	} {
		if got := QueuePrev(c.rows, c.index, c.repeat); got != c.want {
			t.Errorf("QueuePrev(%q, %d, %d) = %d, want %d", c.rows, c.index, c.repeat, got, c.want)
		}
	}
}
