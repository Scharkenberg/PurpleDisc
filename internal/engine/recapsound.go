package engine

// The year deck's music for a host without a player of its own (the terminal app): a slide's
// sound (RecapSound) on a second player, at half volume, looping while the slide stays, as
// Deezer's story plays it. The account's playback is paused meanwhile (RecapOpened).

import (
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

var recapSound struct {
	sync.Mutex
	p       *audio.Player
	content string // the sound playing
	seq     int    // a newer PlayRecapSound or a stop ends an older loop
	muted   bool
}

// PlayRecapSound plays a slide's sound (a track id or an https URL), looping, until another
// one or StopRecapSound; the same sound again keeps playing. Blocking: off the UI thread. A
// second output that cannot open (macOS plays one) leaves the deck silent.
func PlayRecapSound(content string) {
	recapSound.Lock()
	if content == recapSound.content {
		recapSound.Unlock()
		return
	}
	recapSound.content = content
	recapSound.seq++
	seq := recapSound.seq
	p := recapSound.p
	recapSound.Unlock()
	if p != nil {
		p.Stop()
	}
	url := RecapSound(content)
	if url == "" {
		return
	}
	if p == nil {
		np, err := audio.NewPlayer()
		if err != nil {
			pdlog.Debug("recap sound: %v", err)
			return
		}
		recapSound.Lock()
		if recapSound.p == nil {
			recapSound.p = np
		} else {
			np.Close()
		}
		p = recapSound.p
		recapSound.Unlock()
	}
	plan := &deezer.StreamPlan{CDNURL: url, TrackID: "recap", Format: "MP3_128", Preview: true}
	recapSound.Lock()
	if seq != recapSound.seq {
		recapSound.Unlock()
		return
	}
	p.SetVolume(recapVolume(recapSound.muted))
	recapSound.Unlock()
	p.SetOnFinish(func() { // the preview loops while its slide shows
		recapSound.Lock()
		again := seq == recapSound.seq
		recapSound.Unlock()
		if again {
			go func() { _ = p.Play(plan, 30000) }()
		}
	})
	if err := p.Play(plan, 30000); err != nil {
		pdlog.Debug("recap sound: %v", err)
	}
}

// StopRecapSound ends the deck's music (the deck closed).
func StopRecapSound() {
	recapSound.Lock()
	recapSound.content = ""
	recapSound.seq++
	p := recapSound.p
	recapSound.Unlock()
	if p != nil {
		p.Stop()
	}
}

// SetRecapSoundMuted mutes the deck's music, or plays it again at half volume.
func SetRecapSoundMuted(on bool) {
	recapSound.Lock()
	recapSound.muted = on
	p := recapSound.p
	recapSound.Unlock()
	if p != nil {
		p.SetVolume(recapVolume(on))
	}
}

func recapVolume(muted bool) float64 {
	if muted {
		return 0
	}
	return 0.5
}
