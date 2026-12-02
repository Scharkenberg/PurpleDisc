package deezer

// Live radio: Deezer's livestreams. The Radio page is Pipe dynamicPage("channels/radios"),
// curated for the account's country; a station's streams come from the gateway's
// livestream.getData, each a plain HTTP stream per bitrate and codec; a fingerprinted
// station's current song from livestream.getMedia. Purple Disc plays MP3, AAC (with cgo) and
// HLS streams.

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

var unknownStationCodecs sync.Map

// Station is a radio station.
type Station struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Country     string `json:"country,omitempty"`
	Picture     string `json:"picture,omitempty"`
	// Playable is false for a station with no stream in a codec that plays (MP3, AAC, HLS)
	// and for one Deezer marks unavailable.
	Playable bool `json:"playable"`
	// Fingerprinted stations have their current song in StationNowPlaying.
	Fingerprinted bool            `json:"fingerprinted,omitempty"`
	Streams       []StationStream `json:"-"`
}

// MarshalJSON writes the station with its row kind, "live": every list the engine hands a
// host says what each row is.
func (s Station) MarshalJSON() ([]byte, error) {
	type plain Station
	return json.Marshal(struct {
		plain
		Kind string `json:"kind"`
	}{plain(s), "live"})
}

// StationStream is one of a station's streams.
type StationStream struct {
	Codec   string // "mp3", "aac", "hls"
	Bitrate int    // kbps
	URL     string
}

// stationCodecs are the codecs asked for, as Deezer's Android app asks
// (GetLiveStreamDataRequest$Codec: mp3, aac, hls).
var stationCodecs = []string{"mp3", "aac", "hls"}

// playableCodec reports whether a stream of codec plays: MP3, AAC and HLS (whose segments
// say what they carry).
func playableCodec(codec string) bool {
	switch codec {
	case "mp3", "aac", "hls":
		return true
	}
	return false
}

// SplitStreamTitle splits a station's title "Artist - Title" at its first " - "; a title
// without one is all title. The engine and the terminal app both read titles with it.
func SplitStreamTitle(s string) (artist, title string) {
	if a, t, ok := strings.Cut(s, " - "); ok && strings.TrimSpace(a) != "" && strings.TrimSpace(t) != "" {
		return strings.TrimSpace(a), strings.TrimSpace(t)
	}
	return "", strings.TrimSpace(s)
}

// HLSCodec is the station codec an HLS variant's CODECS attribute names: "aac" for AAC
// (mp4a.40.2 LC, .5 HE-AAC, .29 HE-AAC v2), "mp3" for MPEG audio (mp4a.40.34, mp4a.6b,
// mp4a.69), "" for anything else.
func HLSCodec(codecs string) string {
	for _, c := range strings.Split(codecs, ",") {
		switch c = strings.ToLower(strings.TrimSpace(c)); {
		case c == "mp4a.40.34" || c == "mp4a.6b" || c == "mp4a.69":
			return "mp3"
		case strings.HasPrefix(c, "mp4a.40."):
			return "aac"
		}
	}
	return ""
}

// bitrateSteps are the bitrates stations offer (measured over 276 stations: 32, 48, 64, 80,
// 96, 128, 192, 256 and 320 kbps).
var bitrateSteps = []int{32, 48, 64, 80, 96, 128, 192, 256, 320}

// nextStep is the step above kbps (kbps itself past the last).
func nextStep(kbps int) int {
	for _, s := range bitrateSteps {
		if s > kbps {
			return s
		}
	}
	return kbps
}

// streamScore ranks a stream by its expected sound, in MP3 kilobits:
//   - MP3: its bitrate.
//   - AAC (and HLS, which carries AAC on the stations that offer it): the next step above its
//     bitrate, so AAC a step below an MP3 stream ties it and wins on the lower bitrate.
//   - AAC below 128 kbps is HE-AAC on most stations measured (148 of 192 with a 22.05 or
//     24 kHz core), which sounds better than any MP3 below 128 kbps: at least just under 128,
//     ordered by bitrate.
func streamScore(s StationStream) float64 {
	if s.Codec == "mp3" {
		return float64(s.Bitrate)
	}
	score := float64(nextStep(s.Bitrate))
	if s.Bitrate < 128 {
		score = max(score, 127+float64(s.Bitrate)/1000)
	}
	return score
}

// StationSection is a row of the Radio page.
type StationSection struct {
	Title    string    `json:"title"`
	Stations []Station `json:"stations"`
}

// StationPicture is the URL of a station's logo from its picture md5, size×size.
func StationPicture(md5 string, size int) string {
	if md5 == "" {
		return ""
	}
	return fmt.Sprintf("https://cdn-images.dzcdn.net/images/misc/%s/%dx%d-000000-80-0-0.jpg", md5, size, size)
}

// StationStreamFor picks the stream a station plays at quality q: among the streams this
// build plays and within the setting's cap (128 kbps at Normal; when none is that low, the
// lowest), the best by streamScore; a tie goes to the lower bitrate. ok is false when the
// station has no stream this build plays.
func StationStreamFor(streams []StationStream, q int) (StationStream, bool) {
	var cands []StationStream
	for _, s := range streams {
		if playableCodec(s.Codec) {
			cands = append(cands, s)
		}
	}
	if len(cands) == 0 {
		return StationStream{}, false
	}
	if q <= QualityNormal {
		var capped []StationStream
		lowest := cands[0]
		for _, s := range cands {
			if s.Bitrate <= 128 {
				capped = append(capped, s)
			}
			if s.Bitrate < lowest.Bitrate {
				lowest = s
			}
		}
		if len(capped) == 0 {
			return lowest, true
		}
		cands = capped
	}
	best := cands[0]
	for _, s := range cands[1:] {
		bs, ss := streamScore(best), streamScore(s)
		if ss > bs || ss == bs && s.Bitrate < best.Bitrate {
			best = s
		}
	}
	return best, true
}

// Station reads a station and its streams (gateway livestream.getData).
func (c *Client) Station(id string) (*Station, error) {
	body := `{"livestream_id":` + jsonEsc(id) + `,"supported_codecs":["mp3","aac","hls"]}`
	raw, err := c.gw("livestream.getData", body)
	if err != nil {
		return nil, err
	}
	return parseStation(raw)
}

func parseStation(raw []byte) (*Station, error) {
	var r struct {
		Results struct {
			ID            json.RawMessage `json:"LIVESTREAM_ID"`
			Title         string          `json:"LIVESTREAM_TITLE"`
			Description   string          `json:"LIVESTREAM_DESCRIPTION"`
			ImageMD5      string          `json:"LIVESTREAM_IMAGE_MD5"`
			Country       string          `json:"LIVESTREAM_COUNTRY"`
			Fingerprinted any             `json:"LIVESTREAM_IS_FINGERPRINTED"`
			Available     *bool           `json:"AVAILABLE"`
			URLs          struct {
				Data map[string]map[string]string `json:"data"`
			} `json:"LIVESTREAM_URLS"`
		} `json:"results"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("livestream.getData: %w", err)
	}
	res := r.Results
	// The id comes as a string; read a number too.
	id := strings.Trim(string(res.ID), `"`)
	if id == "" || id == "null" {
		return nil, fmt.Errorf("livestream.getData: no station")
	}
	st := &Station{ID: id, Name: res.Title, Description: res.Description,
		Country: strings.ToUpper(res.Country), Picture: StationPicture(res.ImageMD5, 500)}
	switch v := res.Fingerprinted.(type) {
	case bool:
		st.Fingerprinted = v
	case string:
		st.Fingerprinted = v == "1" || v == "true"
	case float64:
		st.Fingerprinted = v != 0
	}
	for br, codecs := range res.URLs.Data {
		n, err := strconv.Atoi(br)
		if err != nil {
			continue
		}
		for codec, u := range codecs {
			if u == "" {
				continue
			}
			if !slices.Contains(stationCodecs, codec) {
				// A codec the request did not name: noted once, and that stream left out.
				if _, seen := unknownStationCodecs.LoadOrStore(codec+"\x00"+id, true); !seen {
					pdlog.Warn("livestream %s: unknown codec %q left out", id, codec)
				}
				continue
			}
			st.Streams = append(st.Streams, StationStream{Codec: codec, Bitrate: n, URL: u})
		}
	}
	sort.Slice(st.Streams, func(i, j int) bool {
		a, b := st.Streams[i], st.Streams[j]
		return a.Bitrate < b.Bitrate || a.Bitrate == b.Bitrate && a.Codec < b.Codec
	})
	_, ok := StationStreamFor(st.Streams, QualityHigh)
	st.Playable = ok && (res.Available == nil || *res.Available)
	return st, nil
}

// stationFields reads a Livestream from Pipe.
const stationFields = `id name country cover { urls(pictureRequest: {height: 264, width: 264}) } media { codec { type } }`

// pipeStation is a Livestream as Pipe gives it.
type pipeStation struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Country string `json:"country"`
	Cover   struct {
		URLs []string `json:"urls"`
	} `json:"cover"`
	Media []struct {
		Codec struct {
			Type string `json:"type"`
		} `json:"codec"`
	} `json:"media"`
}

func (p pipeStation) station() Station {
	st := Station{ID: p.ID, Name: p.Name, Country: strings.ToUpper(p.Country)}
	if len(p.Cover.URLs) > 0 {
		st.Picture = p.Cover.URLs[0]
	}
	for _, m := range p.Media {
		if playableCodec(strings.ToLower(m.Codec.Type)) {
			st.Playable = true
		}
	}
	if len(p.Media) == 0 {
		st.Playable = true // the media list is not always filled: the stream decides
	}
	return st
}

// stationsPerSection is how many stations a Radio page row reads: more makes Pipe
// refuse the query for its complexity (measured 2026-11-30).
const stationsPerSection = 12

// RadioSections reads the Radio page: its rows of stations, for the account's country.
// A row Pipe fails to fill is left out.
func (c *Client) RadioSections() ([]StationSection, error) {
	q := `query RadioPage { dynamicPage(uri: "channels/radios") { sections(first: 20, support: [SMALL_HORIZONTAL_GRID]) { edges { node { ... on SmallHorizontalGridSection { title content(support: [LIVESTREAM]) { items(limit: ` +
		strconv.Itoa(stationsPerSection) + `) { nodes { item { ... on Livestream { ` + stationFields + ` } } } } } } } } } } }`
	var r struct {
		DynamicPage struct {
			Sections struct {
				Edges []struct {
					Node *struct {
						Title   string `json:"title"`
						Content *struct {
							Items *struct {
								Nodes []struct {
									Item pipeStation `json:"item"`
								} `json:"nodes"`
							} `json:"items"`
						} `json:"content"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"sections"`
		} `json:"dynamicPage"`
	}
	if err := c.pipePartial("RadioPage", q, nil, &r); err != nil {
		return nil, err
	}
	var out []StationSection
	for _, e := range r.DynamicPage.Sections.Edges {
		n := e.Node
		if n == nil || n.Content == nil || n.Content.Items == nil {
			continue
		}
		sec := StationSection{Title: n.Title}
		for _, it := range n.Content.Items.Nodes {
			if it.Item.ID != "" {
				sec.Stations = append(sec.Stations, it.Item.station())
			}
		}
		if len(sec.Stations) > 0 {
			out = append(out, sec)
		}
	}
	return out, nil
}

// SearchStations searches stations by name (Pipe search livestreams).
func (c *Client) SearchStations(query string, n int) ([]Station, error) {
	q := `query SearchStations($query: String!, $first: Int!) { search(query: $query) { results { livestreams(first: $first) { edges { node { ` + stationFields + ` } } } } } }`
	var r struct {
		Search struct {
			Results struct {
				Livestreams struct {
					Edges []struct {
						Node pipeStation `json:"node"`
					} `json:"edges"`
				} `json:"livestreams"`
			} `json:"results"`
		} `json:"search"`
	}
	if err := c.pipe("SearchStations", q, map[string]any{"query": query, "first": n}, &r); err != nil {
		return nil, err
	}
	out := make([]Station, 0, len(r.Search.Results.Livestreams.Edges))
	for _, e := range r.Search.Results.Livestreams.Edges {
		if e.Node.ID != "" {
			out = append(out, e.Node.station())
		}
	}
	return out, nil
}

// StationNowPlaying is the song a fingerprinted station plays now (gateway
// livestream.getMedia); a zero Track when Deezer has none.
func (c *Client) StationNowPlaying(id string) (Track, error) {
	raw, err := c.gw("livestream.getMedia", `{"LIVESTREAM_ID":`+jsonEsc(id)+`}`)
	if err != nil {
		return Track{}, err
	}
	var r struct {
		Results struct {
			ID     json.Number `json:"SNG_ID"`
			Title  string      `json:"SNG_TITLE"`
			Artist string      `json:"ART_NAME"`
			Album  string      `json:"ALB_TITLE"`
			Cover  string      `json:"ALB_PICTURE"`
		} `json:"results"`
	}
	if json.Unmarshal(raw, &r) != nil {
		return Track{}, nil
	}
	t := Track{ID: r.Results.ID.String(), Name: r.Results.Title, AlbumName: r.Results.Album}
	if r.Results.Artist != "" {
		t.Artists = []Artist{{Name: r.Results.Artist}}
	}
	if r.Results.Cover != "" {
		t.ArtworkURL = "https://cdn-images.dzcdn.net/images/cover/" + url.PathEscape(r.Results.Cover) + "/500x500-000000-80-0-0.jpg"
	}
	return t, nil
}

// StationPlan is the stream plan of a station at the client's quality; an error when none
// of its streams plays here.
func (c *Client) StationPlan(st *Station) (*StreamPlan, error) {
	s, ok := StationStreamFor(st.Streams, c.Quality())
	if !ok || !st.Playable {
		return nil, fmt.Errorf("%s: no stream Purple Disc can play", st.Name)
	}
	return &StreamPlan{CDNURL: s.URL, TrackID: st.ID, Format: fmt.Sprintf("%s_%d", strings.ToUpper(s.Codec), s.Bitrate), Live: true, Codec: s.Codec, Quality: c.Quality()}, nil
}
