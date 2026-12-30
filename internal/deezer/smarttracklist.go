package deezer

import "strings"

// SmartPrefix opens the id of a smart tracklist: Deezer's playlists made for the account ("My
// Top 2026", "My 2026 catch-up", "My favourite female voices"), links /smarttracklist/<id>.
// They are read through Pipe and go through the apps as playlists whose id is SmartPrefix +
// their own, so every app's playlist page shows them.
const SmartPrefix = "smart:"

// IsSmart reports whether a playlist id names a smart tracklist.
func IsSmart(id string) bool { return strings.HasPrefix(id, SmartPrefix) }

// pipeSmartTracklist is Pipe's smart tracklist as the recap's month and SmartTracklist read it.
type pipeSmartTracklist struct {
	ID       string       `json:"id"`
	Title    string       `json:"title"`
	SubTitle string       `json:"subTitle"`
	Cover    *pipePicture `json:"cover"`
	Tracks   struct {
		Edges []struct {
			Node *pipeRecapTrack `json:"node"`
		} `json:"edges"`
	} `json:"tracks"`
}

// SmartTracklist reads a smart tracklist's header and tracks (up to Pipe's 100) in one call:
// the header's title, its subtitle as the owner, its cover (else the first track's).
func (c *Client) SmartTracklist(id string) (Playlist, []Track, error) {
	var r struct {
		SmartTracklist *pipeSmartTracklist `json:"smartTracklist"`
	}
	q := `query SmartTracklist($id: String!) { smartTracklist(smartTracklistId: $id) { id title subTitle cover { ` + pictureField +
		` } tracks(first: 100) { edges { node { ` + recapTrackFields + ` } } } } }`
	if err := c.pipePartial("SmartTracklist", q, map[string]any{"id": strings.TrimPrefix(id, SmartPrefix)}, &r); err != nil {
		return Playlist{}, nil, err
	}
	s := r.SmartTracklist
	if s == nil {
		return Playlist{}, nil, ErrNotFound
	}
	var ts []Track
	for _, e := range s.Tracks.Edges {
		if t := e.Node.track(); t.ID != "" {
			ts = append(ts, t)
		}
	}
	p := Playlist{ID: id, Name: s.Title, Owner: s.SubTitle, TrackCount: len(ts), ArtworkURL: s.Cover.url()}
	if p.ArtworkURL == "" && len(ts) > 0 {
		p.ArtworkURL = ts[0].ArtworkURL
	}
	return p, ts, nil
}
