package deezer

import "net/url"

// ShareURL is the deezer.com link of an item every app shares or copies: kind is "track",
// "album", "artist", "playlist", "podcast" (or "show"), "episode" or "livestream"; "" for any
// other kind or an empty id.
func ShareURL(kind, id string) string {
	switch kind {
	case "podcast":
		kind = "show"
	case "track", "album", "artist", "playlist", "show", "episode", "livestream":
	default:
		return ""
	}
	if id == "" {
		return ""
	}
	return "https://www.deezer.com/" + kind + "/" + url.PathEscape(id)
}
