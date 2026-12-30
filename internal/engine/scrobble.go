package engine

// Scrobbling to ListenBrainz on the listen hook (listenStarted, listenEnded): now-playing at a
// track's start, a scrobble once the play counts (scrobble.Counts); songs only. Nothing runs while
// no account is connected. A send that fails waits in the account file (at most
// accountdata.MaxScrobbles) and goes out with the next one. Last.fm needs nothing here: the
// Deezer account's own connection scrobbles the listens the engine reports.
//
// The session is kept as each host keeps the ARL: in scrobble.json in the config folder, or by a
// host that keeps its secrets itself (SetScrobbleSession, ScrobbleSession).

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/accountdata"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/scrobble"
)

const scrobbleFile = "scrobble.json"

var scrob struct {
	mu        sync.Mutex
	loaded    bool
	hostKeeps bool             // the host stores the session (SetScrobbleSession)
	session   scrobble.Session // Key "" while none
	playing   *scrobble.Track  // the song that started, until it ends
	playingID string
	err       string   // ListenBrainz's last refusal
	todo      []func() // sends waiting, in order
	draining  bool     // a goroutine is sending them
}

// scrobbleSend queues fn behind the sends before it; one goroutine sends them in order, then ends.
func scrobbleSend(fn func()) {
	scrob.mu.Lock()
	scrob.todo = append(scrob.todo, fn)
	idle := !scrob.draining
	scrob.draining = true
	scrob.mu.Unlock()
	if idle {
		spawn(func() {
			for {
				scrob.mu.Lock()
				if len(scrob.todo) == 0 {
					scrob.draining = false
					scrob.mu.Unlock()
					return
				}
				fn := scrob.todo[0]
				scrob.todo = scrob.todo[1:]
				scrob.mu.Unlock()
				fn()
			}
		})
	}
}

// scrobbleSessionLocked returns the session, read from scrobble.json on first use.
func scrobbleSessionLocked() *scrobble.Session {
	if !scrob.loaded {
		scrob.loaded = true
		if dir, err := config.Dir(); err == nil {
			if b, err := os.ReadFile(filepath.Join(dir, scrobbleFile)); err == nil {
				_ = json.Unmarshal(b, &scrob.session)
			}
		}
	}
	return &scrob.session
}

// saveScrobbleLocked writes scrobble.json, unless the host keeps the session.
func saveScrobbleLocked() error {
	if scrob.hostKeeps {
		return nil
	}
	b, _ := json.Marshal(scrob.session)
	return config.WriteFile(scrobbleFile, string(b))
}

// SetScrobbleSession hands the engine the session a host keeps itself (its secure store), as
// ScrobbleSession gave it; from then on the engine writes no file. "" is none.
func SetScrobbleSession(js string) {
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	scrob.loaded, scrob.hostKeeps, scrob.session = true, true, scrobble.Session{}
	_ = json.Unmarshal([]byte(js), &scrob.session)
}

// ScrobbleSession is the session as JSON, for a host that keeps it itself.
func ScrobbleSession() string {
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	b, _ := json.Marshal(scrobbleSessionLocked())
	return string(b)
}

// DeezerLastFM is the Deezer account page where the account connects Last.fm (Deezer's help,
// "How to link your Last.fm account").
const DeezerLastFM = "https://www.deezer.com/account/share"

// Scrobbling is ListenBrainz's row in the settings: Name is the connected account ("" none),
// Error the service's last refusal in its own words, until a send goes through; LastFM is
// DeezerLastFM, for the line beside it.
type Scrobbling struct {
	Name   string `json:"name,omitempty"`
	Error  string `json:"error,omitempty"`
	LastFM string `json:"lastfm"`
}

// ScrobbleState is the row as it stands.
func ScrobbleState() Scrobbling {
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	s := scrobbleSessionLocked()
	r := Scrobbling{Error: scrob.err, LastFM: DeezerLastFM}
	if s.Key != "" {
		r.Name = s.Name
	}
	return r
}

// ScrobbleConnect checks the user token and keeps it (scrobble.ErrToken when refused).
func ScrobbleConnect(token string) error {
	token = strings.TrimSpace(token)
	name, err := scrobble.ListenBrainzUser(token)
	if err != nil {
		return err
	}
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	*scrobbleSessionLocked() = scrobble.Session{Name: name, Key: token}
	scrob.err = ""
	return saveScrobbleLocked()
}

// ScrobbleDisconnect forgets the session and the plays waiting for it.
func ScrobbleDisconnect() error {
	scrob.mu.Lock()
	*scrobbleSessionLocked() = scrobble.Session{}
	scrob.err = ""
	scrob.todo = nil // sends queued for the old session never go out
	err := saveScrobbleLocked()
	scrob.mu.Unlock()
	if uerr := accountdata.SetScrobbles(offlineUser(), nil); err == nil {
		err = uerr
	}
	return err
}

// connectedScrobble is the session; ok false while none is connected.
func connectedScrobble() (scrobble.Session, bool) {
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	s := *scrobbleSessionLocked()
	return s, s.Key != ""
}

// scrobbleStarted sends a song's now-playing and keeps it until it ends.
func scrobbleStarted(t deezer.Track, kind string) {
	s, ok := connectedScrobble()
	if !ok {
		return
	}
	scrob.mu.Lock()
	scrob.playing, scrob.playingID = nil, ""
	scrob.mu.Unlock()
	if kind != "" || t.Live || t.ID == "" {
		return
	}
	tr := scrobble.Track{Artist: t.ArtistLine(), Title: t.Name, Album: t.AlbumName, Duration: t.DurationMS / 1000, Played: time.Now().Unix()}
	if len(t.Artists) > 0 {
		tr.Artist = t.Artists[0].Name
	}
	scrob.mu.Lock()
	scrob.playing, scrob.playingID = &tr, t.ID
	scrob.mu.Unlock()
	scrobbleSend(func() { scrobbleAnswered(scrobble.ListenBrainzNowPlaying(s.Key, tr)) })
}

// scrobbleEnded scrobbles the song that started once what was heard of it counts.
func scrobbleEnded(li audio.Listen) {
	scrob.mu.Lock()
	tr, id := scrob.playing, scrob.playingID
	scrob.playing, scrob.playingID = nil, ""
	scrob.mu.Unlock()
	if tr == nil || id != li.TrackID || !scrobble.Counts(tr.Duration*1000, li.HeardMS) {
		return
	}
	s, ok := connectedScrobble()
	if !ok {
		return
	}
	uid := offlineUser()
	scrobbleSend(func() { sendScrobbles(uid, s, *tr) })
}

// sendScrobbles sends the plays waiting and tr, in batches, oldest first. A batch the service
// refused is dropped; from one that can pass (no answer, or the service busy) on, the plays wait
// in the account file.
func sendScrobbles(uid string, s scrobble.Session, tr scrobble.Track) {
	// Disconnected (or another account's session) since this send was queued: nothing goes
	// out with the old token, and nothing is written back for the next account.
	still := func() bool { cur, ok := connectedScrobble(); return ok && cur.Key == s.Key }
	if !still() {
		return
	}
	todo := accountdata.Scrobbles(uid)
	waited := len(todo)
	todo = append(todo, tr)
	for len(todo) > 0 {
		if !still() {
			return
		}
		n := min(len(todo), scrobble.Batch)
		if !scrobbleAnswered(scrobble.ListenBrainzSubmit(s.Key, todo[:n])) {
			break
		}
		todo = todo[n:]
	}
	if waited == 0 && len(todo) == 0 || !still() {
		return // nothing waited and nothing waits (or the session ended): the file stays
	}
	if err := accountdata.SetScrobbles(uid, todo); err != nil {
		pdlog.Warn("scrobbles waiting: %v", err)
	}
}

// scrobbleAnswered notes the service's answer to a send and reports whether the plays it carried
// are done with (sent or refused). A refusal is the row's error until a send goes through; a
// revoked session is forgotten, so the row offers Connect again (its plays wait for it).
func scrobbleAnswered(err error) bool {
	if err != nil {
		pdlog.Debug("scrobble: %v", err)
	}
	var se *scrobble.Error
	scrob.mu.Lock()
	defer scrob.mu.Unlock()
	switch {
	case err == nil:
		scrob.err = ""
		return true
	case !errors.As(err, &se):
		return false
	}
	scrob.err = se.Message
	if se.Kind == scrobble.Revoked {
		*scrobbleSessionLocked() = scrobble.Session{}
		if err := saveScrobbleLocked(); err != nil {
			pdlog.Warn("scrobble: %v", err)
		}
	}
	return se.Kind == scrobble.Rejected
}
