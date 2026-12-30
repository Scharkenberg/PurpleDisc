package engine

// Deezer's channels: an editorial page of sections (the year's "Your 2026 channel" is
// "channels/mydeezeryear"; a section's "View all" is another, "channels/module/<id>").

import (
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// RecapChannel is the year's channel on Deezer (the year's last card links it; every app lists it
// beside My Deezer Year).
const RecapChannel = "channels/mydeezeryear"

// Channel reads a channel page in the engine's language.
func Channel(page string) (*deezer.Channel, error) {
	lang, _, _ := strings.Cut(strings.ToLower(strings.ReplaceAll(deezer.Language(), "_", "-")), "-")
	if lang == "" {
		lang = "en"
	}
	return online(func(c *deezer.Client) (*deezer.Channel, error) { return c.ChannelPage(page, lang) })
}

// ChannelJSON is Channel as JSON ({page, title, background, picture, sections}), or {error, kind}.
func ChannelJSON(page string) []byte {
	ch, err := Channel(page)
	return ReplyJSON(ch, err)
}
