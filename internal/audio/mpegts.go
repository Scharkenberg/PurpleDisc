package audio

import (
	"errors"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// tsDemux takes the audio out of MPEG-TS segments: PAT, then PMT, then the first audio
// elementary stream (ADTS AAC, stream type 0x0f; MPEG audio, 0x03 and 0x04), whose PES
// payload is the frames the live decoder reads; a timed-ID3 stream (0x15) gives titles. State
// carries across segments, as the PIDs do.
type tsDemux struct {
	pmtPID   int
	audioPID int
	id3PID   int
	id3      []byte // the ID3 PES being gathered
	onTitle  func(string)
}

const tsPacket = 188

var errTSNoAudio = errors.New("mpegts: no audio stream")

func newTSDemux(onTitle func(string)) *tsDemux {
	return &tsDemux{pmtPID: -1, audioPID: -1, id3PID: -1, onTitle: onTitle}
}

// isTS reports whether b starts as a transport stream (two sync bytes a packet apart, or one
// in a short buffer).
func isTS(b []byte) bool {
	return len(b) > 0 && b[0] == 0x47 && (len(b) <= tsPacket || b[tsPacket] == 0x47)
}

// demux appends the segment's audio payload to out.
func (d *tsDemux) demux(seg []byte, out []byte) ([]byte, error) {
	for len(seg) >= tsPacket {
		if seg[0] != 0x47 {
			// Lost sync: find the next sync byte that repeats a packet later, from the byte
			// right after the bad one (a good packet may start there).
			i := 1
			for i < len(seg) && (seg[i] != 0x47 || i+tsPacket < len(seg) && seg[i+tsPacket] != 0x47) {
				i++
			}
			seg = seg[i:]
			continue
		}
		p := seg[:tsPacket]
		seg = seg[tsPacket:]
		start := p[1]&0x40 != 0
		pid := int(p[1]&0x1f)<<8 | int(p[2])
		afc := p[3] >> 4 & 3
		payload := p[4:]
		if afc&2 != 0 {
			if len(payload) == 0 || int(payload[0]) >= len(payload) {
				continue
			}
			payload = payload[1+int(payload[0]):]
		}
		if afc&1 == 0 {
			continue
		}
		switch pid {
		case 0:
			d.pat(start, payload)
		case d.pmtPID:
			d.pmt(start, payload)
		case d.audioPID:
			out = append(out, pesPayload(start, payload)...)
		case d.id3PID:
			if start {
				d.flushID3()
			}
			d.id3 = append(d.id3, pesPayload(start, payload)...)
		}
	}
	if d.audioPID < 0 {
		return out, errTSNoAudio
	}
	d.flushID3()
	return out, nil
}

// section is a PSI section's body after the pointer field.
func section(start bool, b []byte) []byte {
	if !start || len(b) == 0 || int(b[0])+1 > len(b) {
		return nil
	}
	b = b[1+int(b[0]):]
	if len(b) < 3 {
		return nil
	}
	n := int(b[1]&0x0f)<<8 | int(b[2])
	if 3+n > len(b) || n < 9 {
		return nil
	}
	return b[:3+n-4] // without the CRC
}

func (d *tsDemux) pat(start bool, b []byte) {
	s := section(start, b)
	for i := 8; i+4 <= len(s); i += 4 {
		if prog := int(s[i])<<8 | int(s[i+1]); prog != 0 {
			d.pmtPID = int(s[i+2]&0x1f)<<8 | int(s[i+3])
			return
		}
	}
}

func (d *tsDemux) pmt(start bool, b []byte) {
	s := section(start, b)
	if len(s) < 12 {
		return
	}
	info := int(s[10]&0x0f)<<8 | int(s[11])
	for i := 12 + info; i+5 <= len(s); {
		typ := s[i]
		pid := int(s[i+1]&0x1f)<<8 | int(s[i+2])
		esInfo := int(s[i+3]&0x0f)<<8 | int(s[i+4])
		switch typ {
		case 0x0f, 0x03, 0x04:
			if d.audioPID < 0 {
				d.audioPID = pid
			}
		case 0x15:
			d.id3PID = pid
		}
		i += 5 + esInfo
	}
}

// pesPayload strips a PES header from the packet that starts it.
func pesPayload(start bool, b []byte) []byte {
	if !start {
		return b
	}
	if len(b) < 9 || b[0] != 0 || b[1] != 0 || b[2] != 1 {
		return nil
	}
	h := 9 + int(b[8])
	if h > len(b) {
		return nil
	}
	return b[h:]
}

func (d *tsDemux) flushID3() {
	if len(d.id3) > 0 {
		if t := id3Title(d.id3); t != "" {
			d.onTitle(t)
		}
	}
	d.id3 = d.id3[:0]
}

// id3Title is "Artist - Title" from an ID3v2 tag's TPE1 and TIT2 (or what of them there is),
// "" without either.
func id3Title(b []byte) string {
	if len(b) < 10 || string(b[:3]) != "ID3" {
		return ""
	}
	ver := b[3]
	body := b[10:min(len(b), deezer.ID3Size(b))]
	var artist, title string
	for len(body) >= 10 && body[0] != 0 {
		id := string(body[:4])
		n := int(body[4])<<24 | int(body[5])<<16 | int(body[6])<<8 | int(body[7])
		if ver >= 4 {
			n = int(body[4]&0x7f)<<21 | int(body[5]&0x7f)<<14 | int(body[6]&0x7f)<<7 | int(body[7]&0x7f)
		}
		if n <= 0 || 10+n > len(body) {
			break
		}
		switch id {
		case "TIT2":
			title = id3Text(body[10 : 10+n])
		case "TPE1":
			artist = id3Text(body[10 : 10+n])
		}
		body = body[10+n:]
	}
	switch {
	case artist != "" && title != "":
		return artist + " - " + title
	case title != "":
		return title
	}
	return artist
}

// id3Text decodes a text frame: Latin-1, UTF-16 with BOM, UTF-16BE, UTF-8.
func id3Text(b []byte) string {
	if len(b) == 0 {
		return ""
	}
	enc, b := b[0], b[1:]
	switch enc {
	case 1, 2:
		be := enc == 2
		if len(b) >= 2 && (b[0] == 0xff && b[1] == 0xfe || b[0] == 0xfe && b[1] == 0xff) {
			be, b = b[0] == 0xfe, b[2:]
		}
		u := make([]uint16, 0, len(b)/2)
		for i := 0; i+1 < len(b); i += 2 {
			c := uint16(b[i])<<8 | uint16(b[i+1])
			if !be {
				c = uint16(b[i+1])<<8 | uint16(b[i])
			}
			if c == 0 {
				break
			}
			u = append(u, c)
		}
		return string(utf16.Decode(u))
	case 3:
		s := string(trimNul(b))
		if utf8.ValidString(s) {
			return s
		}
		return ""
	default:
		r := make([]rune, 0, len(b))
		for _, c := range trimNul(b) {
			r = append(r, rune(c))
		}
		return string(r)
	}
}

func trimNul(b []byte) []byte {
	for i, c := range b {
		if c == 0 {
			return b[:i]
		}
	}
	return b
}
