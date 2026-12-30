package deezer

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sync"
)

// ---- shared REST DTOs ----

type restAlbumDTO struct {
	ID          json.Number `json:"id"`
	Title       string      `json:"title"`
	Artist      restArtist  `json:"artist"`
	CoverMedium string      `json:"cover_medium"`
}

func (a restAlbumDTO) toAlbum() Album {
	return Album{
		ID:         a.ID.String(),
		Name:       a.Title,
		Artists:    []Artist{{ID: a.Artist.ID.String(), Name: a.Artist.Name}},
		ArtworkURL: a.CoverMedium,
	}
}

// restUser is a playlist's creator in the public REST API.
type restUser struct {
	ID   json.Number `json:"id"`
	Name string      `json:"name"`
}

type restArtistDTO struct {
	ID            json.Number `json:"id"`
	Name          string      `json:"name"`
	PictureMedium string      `json:"picture_medium"`
	NbFan         int         `json:"nb_fan"`
}

func (a restArtistDTO) toArtistInfo() ArtistInfo {
	return ArtistInfo{
		ID:         a.ID.String(),
		Name:       a.Name,
		ArtworkURL: a.PictureMedium,
		NbFans:     a.NbFan,
	}
}

// Charts fetches the global top tracks/albums/artists/playlists from the public
// REST /chart endpoint (no auth). Pass genreID "0" for the global chart.
func (c *Client) Charts(genreID string) (*Chart, error) {
	if genreID == "" {
		genreID = "0"
	}
	b, err := c.restGet("/chart/" + url.PathEscape(genreID) + "?limit=50")
	if err != nil {
		return nil, err
	}
	var r struct {
		Tracks    struct{ Data []restTrackDTO }  `json:"tracks"`
		Albums    struct{ Data []restAlbumDTO }  `json:"albums"`
		Artists   struct{ Data []restArtistDTO } `json:"artists"`
		Playlists struct {
			Data []struct {
				ID            json.Number `json:"id"`
				Title         string      `json:"title"`
				User          restUser    `json:"user"`
				NbTracks      int         `json:"nb_tracks"`
				PictureMedium string      `json:"picture_medium"`
			}
		} `json:"playlists"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	ch := &Chart{}
	for _, t := range r.Tracks.Data {
		ch.Tracks = append(ch.Tracks, t.toTrack())
	}
	for _, a := range r.Albums.Data {
		ch.Albums = append(ch.Albums, a.toAlbum())
	}
	for _, a := range r.Artists.Data {
		ch.Artists = append(ch.Artists, a.toArtistInfo())
	}
	for _, p := range r.Playlists.Data {
		ch.Playlists = append(ch.Playlists, Playlist{
			ID: p.ID.String(), Name: p.Title, Owner: p.User.Name, OwnerID: p.User.ID.String(),
			TrackCount: p.NbTracks, ArtworkURL: p.PictureMedium,
		})
	}
	return ch, nil
}

// Genre is a chart genre.
type Genre struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Genres lists the chart genres (public REST /genre), "All" (id "0") first.
func (c *Client) Genres() ([]Genre, error) {
	b, err := c.restGet("/genre")
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []struct {
			ID   json.Number `json:"id"`
			Name string      `json:"name"`
		} `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := []Genre{{ID: "0", Name: "All"}}
	for _, g := range r.Data {
		if g.ID.String() != "0" {
			out = append(out, Genre{ID: g.ID.String(), Name: g.Name})
		}
	}
	return out, nil
}

// artistAlbumsMax bounds the albums an artist page reads with its profile; artistAlbumsPage
// is one REST page of them.
const (
	artistAlbumsMax  = 500
	artistAlbumsPage = 100
)

// ArtistAlbums reads one page of an artist's albums from REST position index, and whether
// REST names a page after it.
func (c *Client) ArtistAlbums(id string, index int) ([]Album, bool, error) {
	var r struct {
		Data []restAlbumDTO `json:"data"`
		Next string         `json:"next"`
	}
	ab, err := c.restGet(fmt.Sprintf("/artist/%s/albums?limit=%d&index=%d", url.PathEscape(id), artistAlbumsPage, index))
	if err != nil {
		return nil, false, err
	}
	if err := json.Unmarshal(ab, &r); err != nil {
		return nil, false, err
	}
	out := make([]Album, 0, len(r.Data))
	for _, a := range r.Data {
		out = append(out, a.toAlbum())
	}
	return out, r.Next != "" && len(r.Data) > 0, nil
}

// ArtistTop lists an artist's most popular tracks (public REST).
func (c *Client) ArtistTop(id string) ([]Track, error) {
	b, err := c.restGet("/artist/" + url.PathEscape(id) + "/top?limit=50")
	if err != nil {
		return nil, err
	}
	var r struct {
		Data []restTrackDTO `json:"data"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := make([]Track, 0, len(r.Data))
	for _, t := range r.Data {
		out = append(out, t.toTrack())
	}
	return out, nil
}

// ArtistPicture is the artist's picture URL (public REST), "" when they have none.
func (c *Client) ArtistPicture(id string) (string, error) {
	b, err := c.restGet("/artist/" + url.PathEscape(id))
	if err != nil {
		return "", err
	}
	var info restArtistDTO
	if err := json.Unmarshal(b, &info); err != nil {
		return "", err
	}
	return info.toArtistInfo().ArtworkURL, nil
}

// ArtistProfile fetches an artist's profile plus top tracks, albums and related
// artists (all public REST, the four calls in parallel). A failure on any
// sub-list is tolerated so a partial profile still renders.
func (c *Client) ArtistProfile(id string) (*ArtistPage, error) {
	page := &ArtistPage{}
	var infoErr error
	var wg sync.WaitGroup
	wg.Go(func() {
		b, err := c.restGet("/artist/" + url.PathEscape(id))
		var info restArtistDTO
		if err == nil {
			err = json.Unmarshal(b, &info)
		}
		page.Artist, infoErr = info.toArtistInfo(), err
	})
	wg.Go(func() { page.Top, _ = c.ArtistTop(id) })
	// Every album, page after page while REST names a next one, up to artistAlbumsMax (the
	// rest, ArtistAlbums from AlbumsNext on, as the page scrolls); an album a later page
	// repeats is listed once (clients key their rows by id).
	wg.Go(func() {
		seen := map[string]bool{}
		for index := 0; index < artistAlbumsMax; index += artistAlbumsPage {
			as, more, err := c.ArtistAlbums(id, index)
			if err != nil {
				return
			}
			for _, a := range as {
				if !seen[a.ID] {
					seen[a.ID] = true
					page.Albums = append(page.Albums, a)
				}
			}
			if !more {
				return
			}
			if index+artistAlbumsPage >= artistAlbumsMax {
				page.AlbumsNext = artistAlbumsMax
			}
		}
	})
	wg.Go(func() {
		var r struct {
			Data []restArtistDTO `json:"data"`
		}
		if rb, err := c.restGet("/artist/" + url.PathEscape(id) + "/related?limit=20"); err == nil && json.Unmarshal(rb, &r) == nil {
			for _, a := range r.Data {
				page.Related = append(page.Related, a.toArtistInfo())
			}
		}
	})
	wg.Wait()
	if infoErr != nil {
		return nil, infoErr
	}
	return page, nil
}

// HasLyrics reports whether Deezer has lyrics for the track (Pipe lyrics { id }), which it
// answers whatever the offer: what Lyrics asks once the offer is known to have none.
func (c *Client) HasLyrics(trackID string) (bool, error) {
	var p struct {
		Track struct {
			Lyrics *struct {
				ID string `json:"id"`
			} `json:"lyrics"`
		} `json:"track"`
	}
	const q = `query LyricsID($trackId: String!) { track(trackId: $trackId) { id lyrics { id } } }`
	err := c.pipe("LyricsID", q, map[string]any{"trackId": trackID}, &p)
	if pe, ok := errors.AsType[*PipeError](err); ok && pe.says("does not exist") {
		return false, nil
	}
	return err == nil && p.Track.Lyrics != nil, err
}

// ErrOffer is Deezer refusing content the account's offer does not include (lyrics on Free).
var ErrOffer = errors.New("not in this account's offer")

// Lyrics fetches a track's lyrics as the web player does, from Pipe (GetLyrics),
// with time-synced lines and their translation when Deezer has them. Pipe's answer is final
// when it says the track has none (empty lyrics) or the offer has none (ErrOffer); gw
// song.getLyrics is asked only when Pipe itself fails (network, HTTP, token).
func (c *Client) Lyrics(trackID string) (*Lyrics, error) {
	var p struct {
		Track struct {
			Lyrics *struct {
				Text  string `json:"text"`
				Lines []struct {
					Line         string `json:"line"`
					Translated   string `json:"lineTranslated"`
					Milliseconds int64  `json:"milliseconds"`
				} `json:"synchronizedLines"`
			} `json:"lyrics"`
		} `json:"track"`
	}
	const q = `query GetLyrics($trackId: String!) { track(trackId: $trackId) { id lyrics { id text synchronizedLines { lrcTimestamp line lineTranslated milliseconds duration } licence copyright writers } } }`
	err := c.pipe("GetLyrics", q, map[string]any{"trackId": trackID}, &p)
	if pe, ok := errors.AsType[*PipeError](err); ok {
		switch {
		case pe.says("not available with your offer"):
			return nil, ErrOffer
		case pe.says("does not exist"):
			return &Lyrics{}, nil
		}
	}
	if err == nil {
		lyr := &Lyrics{}
		if l := p.Track.Lyrics; l != nil {
			lyr.Plain = l.Text
			for _, s := range l.Lines {
				lyr.Synced = append(lyr.Synced, LyricLine{TimeMS: s.Milliseconds, Text: s.Line, Translated: s.Translated})
			}
		}
		return lyr, nil
	}
	// Pipe failed: gw song.getLyrics.
	b, err := c.gw("song.getLyrics", fmt.Sprintf(`{"sng_id":%s}`, jsonEsc(trackID)))
	if err != nil {
		return nil, err
	}
	var r struct {
		Results struct {
			LyricsText string `json:"LYRICS_TEXT"`
			Sync       []struct {
				Milliseconds json.Number `json:"milliseconds"`
				Line         string      `json:"line"`
			} `json:"LYRICS_SYNC_JSON"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	lyr := &Lyrics{Plain: r.Results.LyricsText}
	for _, s := range r.Results.Sync {
		ms, _ := s.Milliseconds.Int64()
		// Blank separator entries are kept for their timing.
		lyr.Synced = append(lyr.Synced, LyricLine{TimeMS: ms, Text: s.Line})
	}
	return lyr, nil
}
