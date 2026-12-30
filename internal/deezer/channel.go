package deezer

// Deezer's channels (deezer.com/channels/<slug>, as the year's last card links "mydeezeryear"): an
// editorial page of sections, each a row of items of a kind. The web player reads one with the
// gateway's page.get (PAGE, VERSION 2.5, SUPPORT: the item kinds each layout may hold, LANG) and
// draws every section from its layout and items (read in its route-page bundle, 2026-12-08); the
// app reads the same page through Pipe's dynamicPage (decompiled 9.0.29.1, PipeDynamicPage: a
// masthead and sections). The gateway form is the one that needs no extra query per item kind.

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ChannelItem is one item of a channel section: Kind as ParseLink names it ("playlist", "album",
// "artist", "podcast", "track", "channel", "story", "live", "" for a link elsewhere), Link its
// deezer.com address (a story's or another site's as it comes).
type ChannelItem struct {
	Kind     string `json:"kind"`
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Picture  string `json:"picture,omitempty"`
	Round    bool   `json:"round,omitempty"` // an artist or a user: a round picture
	Color    string `json:"color,omitempty"` // an external link's card color, as "#F4F4F4"
	Link     string `json:"link,omitempty"`
}

// ChannelSection is a row of a channel: its title, its line under it, its layout as Deezer names
// it ("horizontal-grid", "grid", "large-card", "list", "slideshow", ...) and, when the row has more
// than it shows, the channel page that lists them all ("channels/module/<id>").
type ChannelSection struct {
	Title    string        `json:"title"`
	Subtitle string        `json:"subtitle,omitempty"`
	Layout   string        `json:"layout"`
	More     string        `json:"more,omitempty"`
	Items    []ChannelItem `json:"items"`
}

// Channel is a channel page: its title, the masthead's colors and picture when it has one, its
// sections.
type Channel struct {
	Page       string           `json:"page"`
	Title      string           `json:"title"`
	Background string           `json:"background,omitempty"` // the masthead's color
	Picture    string           `json:"picture,omitempty"`    // the masthead's picture
	Sections   []ChannelSection `json:"sections,omitempty"`   // left out when none: never null on the wire
}

// channelSupport is what the web player says each layout may hold (route-page, its SUPPORT map):
// the page leaves out what the client cannot draw.
func channelSupport() map[string][]string {
	grid := []string{"album", "artist", "artistLineUp", "channel", "livestream", "flow", "playlist", "radio", "show", "smarttracklist", "track", "user", "video-link", "external-link"}
	return map[string][]string{
		"grid": grid, "horizontal-grid": grid, "grid-preview-one": grid, "grid-preview-two": grid, "long-card-horizontal-grid": grid,
		"horizontal-list": {"track", "song"},
		"large-card":      {"album", "external-link", "playlist", "show", "smarttracklist", "video-link"},
		"list":            {"episode"},
		"mini-banner":     {"external-link"},
		"slideshow":       {"album", "artist", "channel", "external-link", "flow", "livestream", "playlist", "show", "smarttracklist", "user", "video-link"},
	}
}

// pictureURL is a Deezer picture of kind (cover, artist, playlist, talk, user, misc) and md5 at
// px pixels, as the web player builds it (getImageSrc).
func pictureURL(kind, md5 string, px int) string {
	if kind == "" || md5 == "" {
		return ""
	}
	return fmt.Sprintf("https://e-cdns-images.dzcdn.net/images/%s/%s/%dx%d-000000-80-0-0.jpg", kind, md5, px, px)
}

// ChannelPage reads a channel ("channels/mydeezeryear", "channels/module/<id>") in lang.
func (c *Client) ChannelPage(page, lang string) (*Channel, error) {
	in, _ := json.Marshal(map[string]any{"PAGE": page, "VERSION": "2.5", "SUPPORT": channelSupport(), "LANG": lang,
		"OPTIONS": []string{"deeplink_newsandentertainment", "deeplink_subscribeoffer"}})
	b, err := c.gw("page.get", string(in))
	if err != nil {
		return nil, err
	}
	return parseChannel(page, b)
}

func parseChannel(page string, b []byte) (*Channel, error) {
	var r struct {
		Results *struct {
			Title    string `json:"title"`
			Masthead *struct {
				Title           string `json:"title"`
				BackgroundColor string `json:"background_color"`
				Pictures        []struct {
					Type string `json:"type"`
					MD5  string `json:"md5"`
				} `json:"pictures"`
			} `json:"masthead"`
			Sections []struct {
				Title    string `json:"title"`
				Subtitle string `json:"subtitle"`
				Layout   string `json:"layout"`
				Related  *struct {
					Target string `json:"target"`
				} `json:"related"`
				Target string `json:"target"`
				More   bool   `json:"hasMoreItems"`
				Items  []struct {
					Type            string `json:"type"`
					ID              string `json:"id"`
					Title           string `json:"title"`
					Subtitle        string `json:"subtitle"`
					Target          string `json:"target"`
					BackgroundColor string `json:"background_color"`
					Pictures        []struct {
						Type string `json:"type"`
						MD5  string `json:"md5"`
					} `json:"pictures"`
				} `json:"items"`
			} `json:"sections"`
		} `json:"results"`
		Error json.RawMessage `json:"error"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, fmt.Errorf("page.get: %w", err)
	}
	if r.Results == nil {
		return nil, ErrNotFound
	}
	ch := &Channel{Page: page, Title: r.Results.Title}
	if m := r.Results.Masthead; m != nil {
		if m.Title != "" {
			ch.Title = m.Title
		}
		ch.Background = m.BackgroundColor
		if len(m.Pictures) > 0 {
			ch.Picture = pictureURL(m.Pictures[0].Type, m.Pictures[0].MD5, 1000)
		}
	}
	for _, s := range r.Results.Sections {
		sec := ChannelSection{Title: s.Title, Subtitle: s.Subtitle, Layout: s.Layout}
		more := s.Target
		if s.Related != nil && s.Related.Target != "" {
			more = s.Related.Target
		}
		if strings.HasPrefix(more, "/channels/") {
			sec.More = strings.TrimPrefix(more, "/")
		}
		for _, it := range s.Items {
			link := it.Target
			if strings.HasPrefix(link, "/") {
				link = "https://www.deezer.com" + link
			}
			kind, id := ParseLink(link)
			item := ChannelItem{Kind: kind, ID: id, Title: it.Title, Subtitle: it.Subtitle, Link: link, Color: it.BackgroundColor,
				Round: it.Type == "artist" || it.Type == "user"}
			if len(it.Pictures) > 0 {
				item.Picture = pictureURL(it.Pictures[0].Type, it.Pictures[0].MD5, 500)
			}
			if item.Title != "" {
				sec.Items = append(sec.Items, item)
			}
		}
		if len(sec.Items) > 0 {
			ch.Sections = append(ch.Sections, sec)
		}
	}
	return ch, nil
}
