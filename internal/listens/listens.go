// Package listens reports plays to Deezer's listen log as its players do: at each
// start gw log.listen carries the ended listen and the starting track. A listen that
// cannot be sent waits in listens.json, with the account that played it, for one
// log.batch_listen by that account.
package listens

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

// Context is the list a track was played from, as Deezer's players name it in
// the log (ctxt): the page type, such as "playlist_page", "album_page",
// "profile_loved" or "dynamic_page_user_radio", and the id of what it shows.
type Context struct {
	Type string `json:"t,omitempty"`
	ID   string `json:"id,omitempty"`
}

// radio reports a context Deezer logs as a radio (listen type 1): Flow, mixes
// and radios, as opposed to tracks picked on demand.
func (c Context) radio() bool {
	for _, s := range []string{"radio", "flow", "mix"} {
		if strings.Contains(c.Type, s) {
			return true
		}
	}
	return false
}

// Start is a track that starts playing.
type Start struct {
	ID      string
	Episode bool // a podcast episode, else a song
	Live    bool // a radio station (ID is the station's)
	Context Context
	Shuffle bool
	Repeat  int // 0 off, 1 all, 2 one
}

// Sender sends the log: a logged-in client, which adds the device (the web
// player's build) to each listen, and keeps Deezer's clock.
type Sender interface {
	LogListen(params json.RawMessage, next *deezer.ListenMedia) error
	LogListens(params []json.RawMessage) error
	ServerNow() time.Time
	UserID() string
}

// Log follows the tracks a player plays and reports them.
type Log struct {
	sender func() Sender // the online client, nil while offline
	user   func() string // the account playing, offline too
	grace  time.Duration // how long a listen that ended waits for the next start

	mu        sync.Mutex
	open      *session        // the track playing
	ended     json.RawMessage // the listen that ended, until the next start or the grace
	endedUser string          // the account that played it
	timer     *time.Timer

	qMu      sync.Mutex
	queue    []job // sends waiting, in order
	draining bool  // a goroutine is sending them
	sends    sync.WaitGroup

	// The listens kept to send later, read from listens.json once and written when they
	// change; only the draining goroutine touches them.
	kept       []kept
	keptLoaded bool
}

type session struct {
	start  Start
	user   string // the account that played it
	ts     int64  // when it started (unix s)
	stream string
}

// kept is a listen kept to send later, with the account that played it (an entry of
// listens.json; one without an account, kept before they carried it, is dropped).
type kept struct {
	User   string          `json:"u"`
	Params json.RawMessage `json:"p"`
}

// New makes a Log that sends through sender's client (nil while offline); user is the
// account playing, which a listen keeps.
func New(sender func() Sender, user func() string) *Log {
	return &Log{sender: sender, user: user, grace: 5 * time.Second}
}

// Started reports that s starts playing: the listen that ended goes with it.
func (l *Log) Started(s Start) {
	// On Deezer's clock, as the web player stamps it; offline, on ours.
	ts := time.Now()
	if snd := l.sender(); snd != nil {
		ts = snd.ServerNow()
	}
	user := l.user()
	l.mu.Lock()
	ended, endedUser := l.takeEndedLocked()
	l.open = &session{start: s, user: user, ts: ts.Unix(), stream: deezer.NewUUID()}
	l.mu.Unlock()
	if ended != nil && endedUser != user { // another account's: alone, kept for it
		l.send(ended, nil, endedUser)
		ended = nil
	}
	l.send(ended, &deezer.ListenMedia{ID: s.ID, Type: mediaType(s)}, user)
}

// Ended reports what was heard of a track that stopped playing. A track this
// log did not see start is not reported.
func (l *Log) Ended(li audio.Listen) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.open == nil || l.open.start.ID != li.TrackID {
		return
	}
	if prev, user := l.takeEndedLocked(); prev != nil {
		l.send(prev, nil, user)
	}
	l.ended, l.endedUser = params(l.open, li), l.open.user
	l.open = nil
	l.timer = time.AfterFunc(l.grace, l.SendEnded)
}

// SendEnded sends the listen that ended now, not at the next start: before the client
// goes or changes (a sign-out, another account).
func (l *Log) SendEnded() {
	l.mu.Lock()
	ended, user := l.takeEndedLocked()
	l.mu.Unlock()
	if ended != nil {
		l.send(ended, nil, user)
	}
}

// takeEndedLocked returns the listen that ended and its account, and forgets it.
func (l *Log) takeEndedLocked() (json.RawMessage, string) {
	if l.timer != nil {
		l.timer.Stop()
		l.timer = nil
	}
	p, u := l.ended, l.endedUser
	l.ended, l.endedUser = nil, ""
	return p, u
}

// Flush sends the listens kept for later of the client's account, when there is a client.
func (l *Log) Flush() { l.send(nil, nil, "") }

// send queues params and next (either may be nil) of user's play for the sender
// goroutine, which sends them after those before (send).
func (l *Log) send(params json.RawMessage, next *deezer.ListenMedia, user string) {
	l.sends.Add(1)
	l.qMu.Lock()
	l.queue = append(l.queue, job{params, next, user})
	idle := !l.draining
	l.draining = true
	l.qMu.Unlock()
	if idle {
		go l.drain()
	}
}

// job is one send.
type job struct {
	params json.RawMessage
	next   *deezer.ListenMedia
	user   string // the account that played it; "" for the client's
}

// drain sends the queued jobs in order, then ends. With no client, a client of another
// account, or when a send fails for want of a network, its params are kept for later
// with their account; one the gateway refuses is dropped. After a send that worked, the
// listens kept for the client's account go in one batch, which is likewise kept only
// when the network failed.
func (l *Log) drain() {
	for {
		l.qMu.Lock()
		if len(l.queue) == 0 {
			l.draining = false
			l.qMu.Unlock()
			return
		}
		j := l.queue[0]
		l.queue = l.queue[1:]
		l.qMu.Unlock()
		s := l.sender()
		uid := ""
		if s != nil {
			uid = s.UserID()
			if j.user == "" {
				j.user = uid
			} else if j.user != uid {
				s = nil // another account's play: kept for that account
			}
		}
		keep := s == nil
		if s != nil && (j.params != nil || j.next != nil) {
			if err := s.LogListen(j.params, j.next); err != nil {
				keep = deezer.IsNoNetwork(err)
				if !keep {
					pdlog.Warn("listen log: dropped: %v", err)
				}
				s = nil
			}
		}
		l.loadKept()
		switch {
		case keep && j.params != nil:
			l.kept = append(l.kept, kept{j.user, j.params})
			l.saveKept()
		case s != nil:
			var mine []json.RawMessage
			var others []kept
			for _, k := range l.kept {
				if k.User == uid {
					mine = append(mine, k.Params)
				} else {
					others = append(others, k)
				}
			}
			if len(mine) == 0 {
				break
			}
			err := s.LogListens(mine)
			if err != nil && deezer.IsNoNetwork(err) {
				break
			}
			if err != nil {
				pdlog.Warn("listen log batch: dropped: %v", err)
			}
			l.kept = others
			l.saveKept()
		}
		l.sends.Done()
	}
}

// loadKept reads listens.json the first time.
func (l *Log) loadKept() {
	if l.keptLoaded {
		return
	}
	l.keptLoaded = true
	for _, raw := range config.LoadListens() {
		var k kept
		if json.Unmarshal(raw, &k) == nil && k.User != "" && len(k.Params) > 0 {
			l.kept = append(l.kept, k)
		}
	}
}

// saveKept writes the kept listens, the newest config.SaveListens keeps.
func (l *Log) saveKept() {
	out := make([]json.RawMessage, 0, len(l.kept))
	for _, k := range l.kept {
		b, _ := json.Marshal(k)
		out = append(out, b)
	}
	if err := config.SaveListens(out); err != nil {
		pdlog.Warn("listens.json: %v", err)
	}
	if n := len(out); n > config.MaxListens {
		l.kept = l.kept[n-config.MaxListens:]
	}
}

// wait waits for the sends under way (tests).
func (l *Log) wait() { l.sends.Wait() }

// mediaType is how the log names what s plays: Deezer's web player logs a station as
// "live_stream" (measured 2026-11-30).
func mediaType(s Start) string {
	switch {
	case s.Live:
		return "live_stream"
	case s.Episode:
		return "episode"
	}
	return "song"
}

// params is the log entry of the listen li of the track s started.
func params(s *session, li audio.Listen) json.RawMessage {
	media := mediaType(s.start)
	b2i := func(b bool) int {
		if b {
			return 1
		}
		return 0
	}
	p := map[string]any{
		"media":      map[string]any{"id": s.start.ID, "type": media, "format": li.Format},
		"type":       b2i(s.start.Context.radio()),
		"stat":       map[string]any{"seek": li.Seeks, "pause": li.Pauses, "sync": b2i(li.Cached)},
		"lt":         li.HeardMS / 1000,
		"ctxt":       logContext(s.start.Context),
		"payload":    map[string]any{},
		"ls":         []any{},
		"ts_listen":  s.ts,
		"is_shuffle": s.start.Shuffle,
		"stream_id":  s.stream,
	}
	if li.Preview {
		p["l_30sec"] = 1
	}
	switch s.start.Repeat {
	case 1:
		p["repeat_type"] = "repeat_all"
	case 2:
		p["repeat_type"] = "repeat_one"
	}
	b, _ := json.Marshal(p)
	return b
}

// logContext is the listen's context as Deezer's log takes it: none for a smart tracklist,
// whose "smart:<id>" is the apps' own id, not a playlist's.
func logContext(c Context) Context {
	if strings.HasPrefix(c.ID, deezer.SmartPrefix) {
		return Context{}
	}
	return c
}
