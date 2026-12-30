package deezer

import (
	"net/url"
	"strings"
)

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
	if kind == "playlist" && IsSmart(id) { // a smart tracklist's own address, as ParseLink reads it
		return "https://www.deezer.com/smarttracklist/" + url.PathEscape(strings.TrimPrefix(id, SmartPrefix))
	}
	return "https://www.deezer.com/" + kind + "/" + url.PathEscape(id)
}

// ParseLink is the item a Deezer link names, as ShareURL writes it and as Deezer's pages
// open them: https://www.deezer.com[/<lang>]/<kind>/<id> or deezer://www.deezer.com/<kind>/<id>.
// The kind is the apps' own: "podcast" for a show, "live" for a station; "" when the link
// names no item.
func ParseLink(link string) (kind, id string) {
	u, err := url.Parse(link)
	if err != nil || (u.Host != "www.deezer.com" && u.Host != "deezer.com") {
		return "", ""
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) >= 3 && len(parts[0]) <= 5 { // a language, as /fr/ or /pt-br/
		parts = parts[1:]
	}
	// A channel ("channels/mydeezeryear", "channels/module/<id>"), its page as the id.
	if len(parts) >= 2 && parts[0] == "channels" && parts[1] != "" {
		return "channel", strings.Join(parts, "/")
	}
	if len(parts) != 2 || parts[1] == "" {
		return "", ""
	}
	switch parts[0] {
	case "smarttracklist": // a playlist made for the account (smarttracklist.go)
		return "playlist", SmartPrefix + parts[1]
	case "show":
		return "podcast", parts[1]
	case "livestream":
		return "live", parts[1]
	case "track", "album", "artist", "playlist", "episode", "story": // a story: "mdy", "mdy-recap", ...
		return parts[0], parts[1]
	}
	return "", ""
}
