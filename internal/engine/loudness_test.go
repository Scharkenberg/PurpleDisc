package engine

import (
	"math"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
)

// Track details carry the loudness, what ReplayGain changes the track by, and the player's
// volume for the playing track only.
func TestAddLoudness(t *testing.T) {
	for _, c := range []struct {
		name    string
		gain    float64
		on      bool
		applied float64
	}{
		{"loud, on", -7.6, true, -7.4},
		{"quiet, on", -16.2, true, 0},
		{"no value, on", 0, true, 0},
		{"loud, off", -7.6, false, 0},
	} {
		var out bridge.TrackInfo
		addLoudness(&out, c.gain, -15, c.on, false, 0.8)
		if out.LoudnessDB != c.gain || out.TargetDB != -15 || out.ReplayGain != c.on || math.Abs(out.AppliedDB-c.applied) > 1e-9 {
			t.Errorf("%s: %+v, want applied %v", c.name, out, c.applied)
		}
		if out.Volume != nil || out.VolumeDB != nil {
			t.Errorf("%s: volume on a track that is not playing", c.name)
		}
	}
	var out bridge.TrackInfo
	addLoudness(&out, -7.6, -15, true, true, 0.8)
	if out.Volume == nil || *out.Volume != 0.8 || out.VolumeDB == nil || math.Abs(*out.VolumeDB-(-5.81)) > 0.01 {
		t.Errorf("playing at 80%%: %+v", out)
	}
	if out.LoudnessLine != "Loudness: -7.6 dB · ReplayGain: -7.4 dB" || out.VolumeLine != "Player volume: 80% (-5.8 dB)" {
		t.Errorf("lines %q, %q", out.LoudnessLine, out.VolumeLine)
	}
	for _, c := range []struct {
		gain float64
		on   bool
		want string
	}{{-16.2, true, "Loudness: -16.2 dB · ReplayGain: no change"}, {0, true, "ReplayGain: no change"}, {-7.6, false, "Loudness: -7.6 dB · ReplayGain: off"}} {
		out = bridge.TrackInfo{}
		addLoudness(&out, c.gain, -15, c.on, false, 1)
		if out.LoudnessLine != c.want || out.VolumeLine != "" {
			t.Errorf("gain %v on %v: %q, %q", c.gain, c.on, out.LoudnessLine, out.VolumeLine)
		}
	}
	out = bridge.TrackInfo{}
	addLoudness(&out, -7.6, -15, true, true, 0)
	if out.Volume == nil || *out.Volume != 0 || out.VolumeDB != nil {
		t.Errorf("playing at 0: volume %v, volumeDb %v", out.Volume, out.VolumeDB)
	}
}
