package control

import (
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"
)

// More is the second set of control callbacks: the host's playback settings and the
// actions of its track menu. Each may be nil; its route then answers 501 (or 404 for
// GET /settings).
type More struct {
	// Settings is the host's playback settings: crossfadeMs, gapless, normalize, quality
	// (0 MP3 128, 1 MP3 320, 2 FLAC), device and devices ([{id,name}]), speed (episodes)
	// and private.
	Settings func() map[string]any
	// SetSetting changes one of Settings' keys; a bad value is an error.
	SetSetting func(key string, value json.RawMessage) error
	// CheckSetting says whether SetSetting would take the value, changing nothing; POST
	// /settings checks every key with it before it applies any.
	CheckSetting func(key string, value json.RawMessage) error
	// Find searches kind "podcasts", "stations" or "top" (the best result).
	Find func(kind, q string) (any, error)
	// Stations lists the account's favorite radio stations.
	Stations func() (any, error)
	// Lyrics are a track's lyrics ("" the playing track).
	Lyrics func(id string) (any, error)
	// TrackAction runs "dontRecommend", "report" (arg the problem) or "addToPlaylist" (arg
	// the playlist id) on a track ("" the playing track).
	TrackAction func(action, id, arg string) error
	// SaveQueue saves the queue as a new playlist titled title and returns its id.
	SaveQueue func(title string) (string, error)
	// Problems are the problems a report names ([{code, label}]) in the language of locale.
	Problems func(locale string) any
}

// SetMore installs the second set of callbacks; call before Start.
func (s *Server) SetMore(m More) { s.more = m }

func (s *Server) moreRoutes(mux *http.ServeMux) {
	mux.HandleFunc("/settings", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodGet {
			s.get(s.handleSettingsGet, true)(w, r)
			return
		}
		s.postStrict(s.handleSettingsSet)(w, r)
	})
	mux.HandleFunc("/find", s.get(s.handleFind, true))
	mux.HandleFunc("/stations", s.get(s.handleStations, true))
	mux.HandleFunc("/lyrics", s.get(s.handleLyrics, true))
	mux.HandleFunc("/track/action", s.postStrict(s.handleTrackAction))
	mux.HandleFunc("/queue/save", s.postStrict(s.handleQueueSave))
	mux.HandleFunc("/problems", s.get(s.handleProblems, true))
}

// postStrict wraps a route that changes the host's settings or the account's library: what
// post checks, and never for the account id alone (accountOnly). The control client between
// the account's own players never calls these.
func (s *Server) postStrict(h http.HandlerFunc) http.HandlerFunc {
	return s.post(func(w http.ResponseWriter, r *http.Request) {
		if s.accountOnly(r) {
			writeJSONError(w, http.StatusUnauthorized, pairingRequired)
			return
		}
		h(w, r)
	})
}

// moreCapabilities are the /whoami command names of the routes above that the host has.
func (s *Server) moreCapabilities() []string {
	var c []string
	for _, k := range []struct {
		name string
		on   bool
	}{
		{"settings", s.more.Settings != nil && s.more.SetSetting != nil},
		{"find", s.more.Find != nil},
		{"stations", s.more.Stations != nil},
		{"lyrics", s.more.Lyrics != nil},
		{"track", s.more.TrackAction != nil},
		{"save", s.more.SaveQueue != nil},
	} {
		if k.on {
			c = append(c, k.name)
		}
	}
	return c
}

func (s *Server) handleSettingsGet(w http.ResponseWriter, r *http.Request) {
	if s.more.Settings == nil {
		writeJSONError(w, http.StatusNotFound, "not available")
		return
	}
	writeJSON(w, s.more.Settings())
}

// handleSettingsSet takes {"key": value, ...}: every key is checked first, and one bad key
// answers 400 with nothing applied. Keys apply in name order.
func (s *Server) handleSettingsSet(w http.ResponseWriter, r *http.Request) {
	if s.more.SetSetting == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	var change map[string]json.RawMessage
	if err := json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&change); err != nil || len(change) == 0 {
		writeJSONError(w, http.StatusBadRequest, "body must be a JSON object of settings")
		return
	}
	keys := slices.Sorted(maps.Keys(change))
	if s.more.CheckSetting != nil {
		for _, k := range keys {
			if err := s.more.CheckSetting(k, change[k]); err != nil {
				writeJSONError(w, http.StatusBadRequest, k+": "+err.Error())
				return
			}
		}
	}
	for _, k := range keys {
		if err := s.more.SetSetting(k, change[k]); err != nil {
			writeJSONError(w, http.StatusBadRequest, k+": "+err.Error())
			return
		}
	}
	s.NotifyStateChanged()
	writeJSON(w, s.more.Settings())
}

func (s *Server) handleFind(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	kind, query := q.Get("kind"), strings.TrimSpace(q.Get("q"))
	if kind != "podcasts" && kind != "stations" && kind != "top" || query == "" {
		writeJSONError(w, http.StatusBadRequest, "kind must be podcasts, stations or top, and q is required")
		return
	}
	if s.more.Find == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	writeReply(w, func() (any, error) { return s.more.Find(kind, query) })
}

func (s *Server) handleStations(w http.ResponseWriter, r *http.Request) {
	if s.more.Stations == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	writeReply(w, s.more.Stations)
}

func (s *Server) handleLyrics(w http.ResponseWriter, r *http.Request) {
	id := r.URL.Query().Get("id")
	if id != "" {
		if _, ok := strictPositiveID(r.URL.Query(), "id"); !ok {
			writeJSONError(w, http.StatusBadRequest, "id must be a non-zero decimal integer")
			return
		}
	}
	if s.more.Lyrics == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	writeReply(w, func() (any, error) { return s.more.Lyrics(id) })
}

// handleTrackAction handles POST /track/action?do=dontRecommend|report|addToPlaylist&id=&arg=.
func (s *Server) handleTrackAction(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	do, id, arg := q.Get("do"), q.Get("id"), strings.TrimSpace(q.Get("arg"))
	if id != "" {
		if _, ok := strictPositiveID(q, "id"); !ok {
			writeJSONError(w, http.StatusBadRequest, "id must be a non-zero decimal integer")
			return
		}
	}
	switch {
	case do != "dontRecommend" && do != "report" && do != "addToPlaylist":
		writeJSONError(w, http.StatusBadRequest, "do must be dontRecommend, report or addToPlaylist")
		return
	case do != "dontRecommend" && arg == "":
		writeJSONError(w, http.StatusBadRequest, "arg is required")
		return
	case s.more.TrackAction == nil:
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	case do == "addToPlaylist":
		if _, ok := strictPositiveID(q, "arg"); !ok {
			writeJSONError(w, http.StatusBadRequest, "arg must be a playlist id")
			return
		}
	case do == "report" && !s.knownProblem(arg):
		writeJSONError(w, http.StatusBadRequest, "arg must be a problem code from /problems")
		return
	}
	if err := s.more.TrackAction(do, id, arg); err != nil {
		writeErr(w, err)
		return
	}
	s.writeStatus(w, r)
}

// knownProblem is whether code is one of the problems /problems lists.
func (s *Server) knownProblem(code string) bool {
	if s.more.Problems == nil {
		return false
	}
	b, err := json.Marshal(s.more.Problems(""))
	if err != nil {
		return false
	}
	var list []map[string]any
	if json.Unmarshal(b, &list) != nil {
		return false
	}
	for _, p := range list {
		for k, v := range p {
			if strings.EqualFold(k, "code") && v == code {
				return true
			}
		}
	}
	return false
}

// maxPlaylistTitle bounds a title a controller gives (Deezer's own limit is lower).
const maxPlaylistTitle = 200

// handleQueueSave handles POST /queue/save?title=: {"id": the new playlist's id}.
func (s *Server) handleQueueSave(w http.ResponseWriter, r *http.Request) {
	title := strings.TrimSpace(r.URL.Query().Get("title"))
	if title == "" || utf8.RuneCountInString(title) > maxPlaylistTitle {
		writeJSONError(w, http.StatusBadRequest, "title is required, at most 200 characters")
		return
	}
	if s.more.SaveQueue == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	id, err := s.more.SaveQueue(title)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, map[string]string{"id": id})
}

// handleProblems handles GET /problems?lang=: what a report can name, in that language.
func (s *Server) handleProblems(w http.ResponseWriter, r *http.Request) {
	if s.more.Problems == nil {
		writeJSONError(w, http.StatusNotImplemented, "not available")
		return
	}
	writeJSON(w, s.more.Problems(r.URL.Query().Get("lang")))
}

// writeReply answers fn's value, or its error as writeErr does.
func writeReply(w http.ResponseWriter, fn func() (any, error)) {
	v, err := fn()
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, v)
}
