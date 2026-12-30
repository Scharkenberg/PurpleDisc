package deezer

import "testing"

func TestLyricsActive(t *testing.T) {
	l := Lyrics{Synced: []LyricLine{{TimeMS: 1000}, {TimeMS: 4000}, {TimeMS: 9000}}}
	for _, c := range []struct {
		pos  int64
		want int
	}{{0, -1}, {999, -1}, {1000, 0}, {3999, 0}, {4000, 1}, {8999, 1}, {9000, 2}, {600000, 2}} {
		if got := l.Active(c.pos); got != c.want {
			t.Errorf("Active(%d) = %d, want %d", c.pos, got, c.want)
		}
	}
	if got := (Lyrics{Plain: "a"}).Active(5000); got != -1 {
		t.Errorf("plain lyrics: %d", got)
	}
}
