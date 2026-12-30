package engine

// Deezer's listen log for local playback: every local start (play, auto-advance,
// promote, episode) is reported with the listen that ended before it (SetOnListenEnd).
// Connect devices log their own plays.

import (
	"sync/atomic"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/history"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/listens"
)

var (
	listenLog = listens.New(func() listens.Sender {
		if c := netClient(); c != nil {
			return c
		}
		return nil
	}, UserID)

	// listenCtx is the list the host plays from (SetListenContext).
	listenCtx atomic.Pointer[listens.Context]
)

// SetListenContext sets the page type ("playlist_page", "album_page", ...) and id the
// listen log gets for every start until the next call; "" for both clears it.
func SetListenContext(pageType, id string) {
	listenCtx.Store(&listens.Context{Type: pageType, ID: id})
}

// ListenContext is the list the host plays from, as last set.
func ListenContext() (pageType, id string) {
	if c := listenCtx.Load(); c != nil {
		return c.Type, c.ID
	}
	return "", ""
}

// listenEnded reports what was heard of a track that stopped to the listen log and the
// scrobble services, unless the session is private.
func listenEnded(li audio.Listen) {
	if Private() {
		return
	}
	listenLog.Ended(li)
	scrobbleEnded(li)
}

// learnRelease runs after each login; tests replace it, as it reaches deezer.com.
var learnRelease = deezer.KeepWebRelease

// listenStarted reports the start of the playing track to the listen log and the scrobble
// services, unless the session is private.
func listenStarted() {
	if Private() {
		return
	}
	t, kind := currentTrackSnapshot()
	scrobbleStarted(t, kind)
	var ctx listens.Context
	if c := listenCtx.Load(); c != nil {
		ctx = *c
	}
	queueMu.Lock()
	shuffle, repeat := engineQ.Shuffle(), int(engineQ.Repeat())
	queueMu.Unlock()
	listenLog.Started(listens.Start{ID: t.ID, Episode: kind == history.KindEpisode, Live: kind == history.KindLive, Context: ctx, Shuffle: shuffle, Repeat: repeat})
}
