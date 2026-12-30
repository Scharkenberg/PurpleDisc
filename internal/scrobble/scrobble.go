// Package scrobble sends what plays to ListenBrainz (submit-listens with a user token). It only
// speaks to the service; when to send is the engine's. Last.fm is Deezer's: the account's own
// connection scrobbles the listens the engine reports.
package scrobble

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// ListenBrainzAPI is the service's address; tests point it at a loopback fake.
var ListenBrainzAPI = "https://api.listenbrainz.org"

// Batch is the most scrobbles one request carries.
const Batch = 50

// client is built per request on the engine's one transport (deezer.Transport), whose hosts
// are the published list (PRIVACY.md).
func client() *http.Client { return deezer.HTTPClient(20 * time.Second) }

// Track is one play: Played is when it started (unix s), 0 for now-playing.
type Track struct {
	Artist   string `json:"artist"`
	Title    string `json:"title"`
	Album    string `json:"album,omitempty"`
	Duration int64  `json:"duration"` // seconds
	Played   int64  `json:"played,omitempty"`
}

// Session is the connected account: its name and its user token.
type Session struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

// Counts reports that a play of a track durationMS long, heard for heardMS, is a scrobble: the
// track is longer than 30 s and was heard for half its length or 4 minutes, whichever is less.
func Counts(durationMS, heardMS int64) bool {
	return durationMS > 30_000 && heardMS >= min(durationMS/2, 240_000)
}

// Kind is what a refused send means for the plays it carried.
type Kind int

const (
	Retry    Kind = iota // the service could not take them now: keep them for the next send
	Rejected             // the service refused them: drop them
	Revoked              // the session is no longer valid: the user connects again
)

// Error is a service's answer that a request failed, with the service's own message. A request
// that got no answer returns the transport's error instead.
type Error struct {
	Kind    Kind
	Message string
}

func (e *Error) Error() string { return e.Message }

// httpError is a reply's status as an Error: 5xx and 429 can pass, anything else is refused.
func httpError(status int, msg string) *Error {
	if msg == "" {
		msg = "HTTP " + strconv.Itoa(status)
	}
	if status >= 500 || status == http.StatusTooManyRequests {
		return &Error{Retry, msg}
	}
	return &Error{Rejected, msg}
}

// ---- ListenBrainz ----

func lb(method, path, token string, body any, out any) error {
	var rd io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, ListenBrainzAPI+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Token "+token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		var e struct {
			Error string `json:"error"`
		}
		_ = json.NewDecoder(resp.Body).Decode(&e)
		if resp.StatusCode == http.StatusUnauthorized {
			return &Error{Revoked, cmp.Or(e.Error, "HTTP 401")}
		}
		return httpError(resp.StatusCode, e.Error)
	}
	if out == nil {
		return nil
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// ErrToken is a ListenBrainz user token the service did not accept; its text, "token", is the
// code hosts show as their own sentence.
var ErrToken = errors.New("token")

// ListenBrainzUser checks a user token and returns its account name (ErrToken when refused).
func ListenBrainzUser(token string) (string, error) {
	var r struct {
		Valid bool   `json:"valid"`
		User  string `json:"user_name"`
	}
	var se *Error
	if err := lb(http.MethodGet, "/1/validate-token", token, nil, &r); errors.As(err, &se) && se.Kind != Retry {
		return "", ErrToken
	} else if err != nil {
		return "", err
	}
	if !r.Valid {
		return "", ErrToken
	}
	return r.User, nil
}

type lbListen struct {
	ListenedAt int64 `json:"listened_at,omitempty"`
	Meta       struct {
		Artist string         `json:"artist_name"`
		Track  string         `json:"track_name"`
		Album  string         `json:"release_name,omitempty"`
		Info   map[string]any `json:"additional_info"`
	} `json:"track_metadata"`
}

func lbPayload(ts []Track) []lbListen {
	out := make([]lbListen, len(ts))
	for i, t := range ts {
		out[i].ListenedAt = t.Played
		out[i].Meta.Artist, out[i].Meta.Track, out[i].Meta.Album = t.Artist, t.Title, t.Album
		out[i].Meta.Info = map[string]any{"media_player": "Purple Disc", "submission_client": "Purple Disc", "duration_ms": t.Duration * 1000}
	}
	return out
}

// ListenBrainzNowPlaying sets the account's playing-now listen.
func ListenBrainzNowPlaying(token string, t Track) error {
	t.Played = 0
	return lb(http.MethodPost, "/1/submit-listens", token, map[string]any{"listen_type": "playing_now", "payload": lbPayload([]Track{t})}, nil)
}

// ListenBrainzSubmit adds plays: one as "single", several as "import".
func ListenBrainzSubmit(token string, ts []Track) error {
	kind := "single"
	if len(ts) > 1 {
		kind = "import"
	}
	return lb(http.MethodPost, "/1/submit-listens", token, map[string]any{"listen_type": kind, "payload": lbPayload(ts)}, nil)
}
