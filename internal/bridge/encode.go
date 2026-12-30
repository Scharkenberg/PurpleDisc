package bridge

import (
	"strconv"
	"unicode/utf8"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// trackList encodes a track list as encoding/json writes []Track from FromTracks, byte for byte
// (field order, omitempty, escaping), in one pass with no reflection and no wire copies: track
// lists are the largest replies.
type trackList []deezer.Track

func (ts trackList) MarshalJSON() ([]byte, error) {
	b := make([]byte, 0, 320*len(ts)+2)
	b = append(b, '[')
	for i := range ts {
		if i > 0 {
			b = append(b, ',')
		}
		b = appendTrack(b, &ts[i])
	}
	return append(b, ']'), nil
}

// appendTrack writes FromTrack(*t) as encoding/json does.
func appendTrack(b []byte, t *deezer.Track) []byte {
	b = append(b, `{"id":`...)
	b = appendString(b, t.ID)
	b = append(b, `,"name":`...)
	b = appendString(b, t.Name)
	b = append(b, `,"durationMs":`...)
	b = strconv.AppendInt(b, t.DurationMS, 10)
	b = append(b, `,"artists":[`...)
	for i, a := range t.Artists {
		if i > 0 {
			b = append(b, ',')
		}
		b = append(b, `{"id":`...)
		b = appendString(b, a.ID)
		b = append(b, `,"name":`...)
		b = appendString(b, a.Name)
		b = append(b, '}')
	}
	b = append(b, `],"artistLine":"`...)
	for i, a := range t.Artists {
		if i > 0 {
			b = append(b, ", "...)
		}
		b = appendEscaped(b, a.Name)
	}
	b = append(b, '"')
	if len(t.Artists) > 0 && t.Artists[0].ID != "" {
		b = append(b, `,"artistId":`...)
		b = appendString(b, t.Artists[0].ID)
	}
	if t.AlbumID != "" {
		b = append(b, `,"albumId":`...)
		b = appendString(b, t.AlbumID)
	}
	b = append(b, `,"albumName":`...)
	b = appendString(b, t.AlbumName)
	b = append(b, `,"artworkUrl":`...)
	b = appendString(b, t.ArtworkURL)
	b = append(b, `,"explicit":`...)
	b = strconv.AppendBool(b, t.Explicit)
	if t.Unavailable {
		b = append(b, `,"unavailable":true`...)
	}
	switch {
	case t.Live:
		b = append(b, `,"kind":"live","live":true,"station":`...)
		b = appendString(b, t.Name)
	case t.Episode:
		b = append(b, `,"kind":"episode"`...)
	default:
		b = append(b, `,"kind":"track"`...)
	}
	if t.AddedAt != 0 {
		b = append(b, `,"addedAt":`...)
		b = strconv.AppendInt(b, t.AddedAt, 10)
	}
	if t.CtxType != "" {
		b = append(b, `,"ctxType":`...)
		b = appendString(b, t.CtxType)
	}
	if t.CtxID != "" {
		b = append(b, `,"ctxId":`...)
		b = appendString(b, t.CtxID)
	}
	return append(b, '}')
}

func appendString(b []byte, s string) []byte {
	b = append(b, '"')
	return append(appendEscaped(b, s), '"')
}

// appendEscaped writes s's content as encoding/json does with HTML escaping (json.Marshal's).
func appendEscaped(b []byte, s string) []byte {
	const hex = "0123456789abcdef"
	start := 0
	for i := 0; i < len(s); {
		c := s[i]
		if c < utf8.RuneSelf {
			if c >= 0x20 && c != '"' && c != '\\' && c != '<' && c != '>' && c != '&' {
				i++
				continue
			}
			b = append(b, s[start:i]...)
			switch c {
			case '"', '\\':
				b = append(b, '\\', c)
			case '\b':
				b = append(b, '\\', 'b')
			case '\f':
				b = append(b, '\\', 'f')
			case '\n':
				b = append(b, '\\', 'n')
			case '\r':
				b = append(b, '\\', 'r')
			case '\t':
				b = append(b, '\\', 't')
			default:
				b = append(b, '\\', 'u', '0', '0', hex[c>>4], hex[c&0xF])
			}
			i++
			start = i
			continue
		}
		r, size := utf8.DecodeRuneInString(s[i:])
		switch {
		case r == utf8.RuneError && size == 1:
			b = append(b, s[start:i]...)
			b = append(b, "\ufffd"...)
		case r == '\u2028' || r == '\u2029':
			b = append(b, s[start:i]...)
			b = append(b, '\\', 'u', '2', '0', '2', hex[r&0xF])
		default:
			i += size
			continue
		}
		i += size
		start = i
	}
	return append(b, s[start:]...)
}
