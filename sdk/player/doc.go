// Package player provides in-process Deezer audio playback via [Player].
//
// The audio output follows the target OS:
//   - Linux and Windows: miniaudio via [github.com/gen2brain/malgo], with
//     output-device selection
//   - macOS: [github.com/ebitengine/oto/v3] (AudioToolbox), since malgo's
//     CoreAudio callback plays choppy there; it plays on the system's output
//
// The decoders (minimp3, dr_flac, FAAD2) are C, so the package needs cgo on every
// OS: built with CGO_ENABLED=0 it does not compile. If you only need API access,
// search, or download/decrypt without local playback, skip this package and use
// [sdk/deezer] alone.
//
// # Basic playback
//
//	p, err := player.NewPlayer()
//	if err != nil { log.Fatal(err) }
//	defer p.Close()
//
//	plan, _ := dzClient.PrepareStream(trackID)
//	p.Play(plan, track.DurationMS)
//
//	// Advance when the track ends.
//	p.SetOnFinish(func() { queue.Advance() })
//
// # Preload for gapless transitions
//
//	p.Preload(nextPlan, nextTrack.DurationMS)
//
// # Volume and ReplayGain
//
//	p.SetVolume(0.8)          // 80 %
//	p.SetReplayGain(true)                 // loudness normalization using the track's gain
//	p.SetReplayGainTarget(c.GainTarget()) // the account's target, after Login
package player
