package audio

import "testing"

// Decoding starts after 2 s of the format (at least 16 KB), or after 15 s (at least 256 KB) when
// the stream comes at under 1.5 times its bitrate.
func TestStartBytes(t *testing.T) {
	cases := []struct {
		kbps int
		rate float64
		want int
	}{
		{128, 0, 32000},
		{64, 0, 16 << 10},
		{1024, 0, 256000},
		{1024, 5e6, 256000},
		{1024, 1.2e6, 1920000},
		{128, 150e3, 256 << 10},
		{320, 479e3, 600000},
		{320, 481e3, 80000},
	}
	for _, c := range cases {
		if got := startBytes(c.kbps, c.rate); got != c.want {
			t.Errorf("startBytes(%d, %.0f) = %d, want %d", c.kbps, c.rate, got, c.want)
		}
	}
}
