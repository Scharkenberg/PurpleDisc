package audio

import (
	"encoding/binary"
	"errors"
	"io"
	"sort"
)

// MP4 audio, as far as stations and episodes need it: AAC in an fMP4 HLS segment (EXT-X-MAP
// init plus moof/mdat fragments) and AAC in a progressive MP4/M4A file. The decoder is opened
// with the track's AudioSpecificConfig and given each access unit as it is.

var errMP4 = errors.New("mp4: no AAC track")

// mp4Box is one box: its type and payload (after the header).
type mp4Box struct {
	typ  string
	data []byte
}

// mp4Boxes splits b into its boxes; a box that runs past b ends the list.
func mp4Boxes(b []byte) []mp4Box {
	var out []mp4Box
	for len(b) >= 8 {
		size := int64(binary.BigEndian.Uint32(b))
		typ := string(b[4:8])
		hdr := int64(8)
		switch size {
		case 1:
			if len(b) < 16 {
				return out
			}
			size, hdr = int64(binary.BigEndian.Uint64(b[8:])), 16
		case 0:
			size = int64(len(b))
		}
		if size < hdr || size > int64(len(b)) {
			return out
		}
		out = append(out, mp4Box{typ, b[hdr:size]})
		b = b[size:]
	}
	return out
}

// mp4Find returns the payload of the box at path (types from the outer one in).
func mp4Find(b []byte, path ...string) []byte {
	for i, t := range path {
		found := false
		for _, bx := range mp4Boxes(b) {
			if bx.typ == t {
				b, found = bx.data, true
				break
			}
		}
		if !found {
			return nil
		}
		if i < len(path)-1 {
			switch t {
			case "stsd": // full box, then an entry count
				if len(b) < 8 {
					return nil
				}
				b = b[8:]
			case "mp4a", "enca": // an audio sample entry's fixed fields
				if len(b) < 28 {
					return nil
				}
				b = b[28:]
			case "meta":
				if len(b) < 4 {
					return nil
				}
				b = b[4:]
			}
		}
	}
	return b
}

// audioSpecificConfig is what an esds box holds: raw is given to the decoder.
type audioSpecificConfig struct {
	raw      []byte
	aot      int // the core object type (2, LC, under SBR and PS)
	sfi      int // the core's sampling-frequency index
	channels int
	ext      int // 5 (SBR) or 29 (SBR and PS) when signalled explicitly, else 0
}

// mp4AAC finds the AudioSpecificConfig of the first AAC track in moov.
func mp4AAC(moov []byte) (audioSpecificConfig, error) {
	for _, trak := range mp4Boxes(moov) {
		if trak.typ != "trak" {
			continue
		}
		for _, entry := range []string{"mp4a", "enca"} {
			esds := mp4Find(trak.data, "mdia", "minf", "stbl", "stsd", entry, "esds")
			if esds == nil {
				continue
			}
			if asc := esdsConfig(esds); asc != nil {
				return parseASC(asc)
			}
		}
	}
	return audioSpecificConfig{}, errMP4
}

// esdsConfig reads the DecoderSpecificInfo (the AudioSpecificConfig) out of an esds box.
func esdsConfig(b []byte) []byte {
	if len(b) < 4 {
		return nil
	}
	b = b[4:] // version and flags
	descr := func(b []byte) (tag byte, body, rest []byte, ok bool) {
		if len(b) < 2 {
			return 0, nil, nil, false
		}
		tag, b = b[0], b[1:]
		n := 0
		for i := 0; i < 4 && len(b) > 0; i++ {
			c := b[0]
			b = b[1:]
			n = n<<7 | int(c&0x7f)
			if c&0x80 == 0 {
				break
			}
		}
		if n > len(b) {
			return 0, nil, nil, false
		}
		return tag, b[:n], b[n:], true
	}
	tag, es, _, ok := descr(b)
	if !ok || tag != 0x03 || len(es) < 3 {
		return nil
	}
	flags := es[2]
	es = es[3:] // ES_ID, flags
	if flags&0x80 != 0 {
		es = es[min(2, len(es)):]
	}
	if flags&0x40 != 0 && len(es) > 0 {
		es = es[min(1+int(es[0]), len(es)):]
	}
	if flags&0x20 != 0 {
		es = es[min(2, len(es)):]
	}
	tag, dc, _, ok := descr(es)
	if !ok || tag != 0x04 || len(dc) < 13 || (dc[0] != 0x40 && (dc[0] < 0x66 || dc[0] > 0x68)) { // MPEG-4 or MPEG-2 AAC
		return nil
	}
	tag, dsi, _, ok := descr(dc[13:])
	if !ok || tag != 0x05 {
		return nil
	}
	return dsi
}

// parseASC reads an AudioSpecificConfig (ISO/IEC 14496-3, 1.6.2.1): the core object type
// under SBR (5) and PS (29), its rate index and the channel configuration.
func parseASC(raw []byte) (audioSpecificConfig, error) {
	r := bitReader{b: raw}
	aot := func() int {
		v := r.bits(5)
		if v == 31 {
			v = 32 + r.bits(6)
		}
		return v
	}
	rateIndex := func() int {
		i := r.bits(4)
		if i == 15 {
			return nearestRateIndex(r.bits(24))
		}
		return i
	}
	c := audioSpecificConfig{raw: raw, aot: aot()}
	c.sfi = rateIndex()
	c.channels = r.bits(4)
	if c.aot == 5 || c.aot == 29 {
		c.ext = c.aot
		rateIndex() // the extension (output) rate
		c.aot = aot()
	}
	if r.err || c.sfi >= len(adtsRates) {
		return c, errors.New("mp4: AudioSpecificConfig cut short")
	}
	if c.aot != 2 {
		return c, errors.New("mp4: an AAC object type other than LC under SBR/PS")
	}
	return c, nil
}

func nearestRateIndex(hz int) int {
	best := 0
	for i, r := range adtsRates {
		if abs(r-hz) < abs(adtsRates[best]-hz) {
			best = i
		}
	}
	return best
}

func abs(x int) int {
	if x < 0 {
		return -x
	}
	return x
}

// fragmentSamples returns the access units of one fMP4 fragment (moof then mdat): the sample
// sizes from trun (or tfhd's default), cut from mdat in order and appended to out.
func fragmentSamples(out [][]byte, seg []byte) ([][]byte, error) {
	var moof, mdat []byte
	for _, bx := range mp4Boxes(seg) {
		switch bx.typ {
		case "moof":
			moof = bx.data
		case "mdat":
			mdat = bx.data
		}
	}
	if moof == nil || mdat == nil {
		return out, errors.New("mp4: a fragment without moof or mdat")
	}
	traf := mp4Find(moof, "traf")
	tfhd := mp4Find(traf, "tfhd")
	defSize := uint32(0)
	if len(tfhd) >= 8 {
		flags := binary.BigEndian.Uint32(tfhd) & 0xffffff
		off := 8 // version/flags, track id
		for _, f := range []struct {
			bit  uint32
			size int
		}{{0x01, 8}, {0x02, 4}, {0x08, 4}} {
			if flags&f.bit != 0 {
				off += f.size
			}
		}
		if flags&0x10 != 0 && len(tfhd) >= off+4 {
			defSize = binary.BigEndian.Uint32(tfhd[off:])
		}
	}
	pos := 0
	for _, bx := range mp4Boxes(traf) {
		if bx.typ != "trun" || len(bx.data) < 8 {
			continue
		}
		t := bx.data
		flags := binary.BigEndian.Uint32(t) & 0xffffff
		count := int(binary.BigEndian.Uint32(t[4:]))
		off := 8
		if flags&0x01 != 0 {
			off += 4
		}
		if flags&0x04 != 0 {
			off += 4
		}
		per := 0
		for _, bit := range []uint32{0x100, 0x200, 0x400, 0x800} {
			if flags&bit != 0 {
				per += 4
			}
		}
		for i := 0; i < count; i++ {
			size := int(defSize)
			if flags&0x200 != 0 {
				at := off + i*per
				if flags&0x100 != 0 {
					at += 4
				}
				if at+4 > len(t) {
					return out, errors.New("mp4: trun cut short")
				}
				size = int(binary.BigEndian.Uint32(t[at:]))
			}
			if size <= 0 || pos+size > len(mdat) {
				return out, errors.New("mp4: a sample past mdat")
			}
			out = append(out, mdat[pos:pos+size])
			pos += size
		}
	}
	return out, nil
}

// bitReader reads MSB-first bits; err is set when it runs out.
type bitReader struct {
	b   []byte
	pos int
	err bool
}

func (r *bitReader) bits(n int) int {
	v := 0
	for range n {
		if r.pos >= len(r.b)*8 {
			r.err = true
			return v
		}
		v = v<<1 | int(r.b[r.pos/8]>>(7-uint(r.pos%8))&1)
		r.pos++
	}
	return v
}

// progressiveMP4 reads AAC from a progressive MP4/M4A file: its sample table (stsz, stsc,
// stco or co64) and the AudioSpecificConfig, so the access units can be read in order or from
// any of them (a seek).
type progressiveMP4 struct {
	r       io.ReadSeeker
	asc     audioSpecificConfig
	offsets []int64  // each sample's offset; nil with a fixed size (offset computes it from runs)
	sizes   []uint32 // nil when every sample has the size fixed
	fixed   uint32
	n       int      // the samples
	chunks  []int64  // the chunks' offsets (stco or co64)
	runs    []mp4Run // the chunks' sample counts, entry by entry
	length  int64    // the file's bytes, 0 while unknown
	buf     []byte   // the access unit read, reused
}

// newProgressiveMP4 reads the file's moov wherever it is (before or after mdat).
func newProgressiveMP4(r io.ReadSeeker) (*progressiveMP4, error) {
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	var moov []byte
	var pos int64
	hdr := make([]byte, 16)
	for moov == nil {
		if _, err := io.ReadFull(r, hdr[:8]); err != nil {
			return nil, errMP4
		}
		size := int64(binary.BigEndian.Uint32(hdr))
		h := int64(8)
		if size == 1 {
			if _, err := io.ReadFull(r, hdr[8:16]); err != nil {
				return nil, errMP4
			}
			size, h = int64(binary.BigEndian.Uint64(hdr[8:])), 16
		}
		if size < h {
			return nil, errMP4
		}
		if string(hdr[4:8]) == "moov" {
			if size > 64<<20 {
				return nil, errors.New("mp4: moov too large")
			}
			moov = make([]byte, size-h)
			if _, err := io.ReadFull(r, moov); err != nil {
				return nil, err
			}
			break
		}
		pos += size
		if _, err := r.Seek(pos, io.SeekStart); err != nil {
			return nil, err
		}
	}
	asc, err := mp4AAC(moov)
	if err != nil {
		return nil, err
	}
	m := &progressiveMP4{r: r, asc: asc}
	if s, ok := r.(interface{ Size() int64 }); ok {
		m.length = s.Size()
	}
	for _, trak := range mp4Boxes(moov) {
		if trak.typ != "trak" || mp4Find(trak.data, "mdia", "minf", "stbl", "stsd", "mp4a") == nil {
			continue
		}
		if err := m.table(mp4Find(trak.data, "mdia", "minf", "stbl")); err != nil {
			return nil, err
		}
		return m, nil
	}
	return nil, errMP4
}

// mp4MaxSamples bounds a file's access units: 2^24 of 1024 samples is 49.7 hours at 96 kHz.
const mp4MaxSamples = 1 << 24

// maxAUSize bounds one AAC access unit: 6144 bits per channel for 8 channels is 6 KB.
const maxAUSize = 0x2000

// mp4Run is a sample-to-chunk entry: chunks [first, last) hold per samples each, the first of
// them sample base.
type mp4Run struct {
	first, last, per int
	base             int64
}

// table reads the sample offsets and sizes. A sample-to-chunk entry must name a chunk the file
// has, in order; the samples are as many as both the size table and the chunks hold, so a
// count no file holds allocates nothing.
func (m *progressiveMP4) table(stbl []byte) error {
	u32 := binary.BigEndian.Uint32
	var chunks []int64
	if stco := mp4Find(stbl, "stco"); len(stco) >= 8 {
		n := int(u32(stco[4:]))
		for i := 0; i < n && 8+4*i+4 <= len(stco); i++ {
			chunks = append(chunks, int64(u32(stco[8+4*i:])))
		}
	} else if co64 := mp4Find(stbl, "co64"); len(co64) >= 8 {
		n := int(u32(co64[4:]))
		for i := 0; i < n && 8+8*i+8 <= len(co64); i++ {
			chunks = append(chunks, int64(binary.BigEndian.Uint64(co64[8+8*i:])))
		}
	}
	stsz, stsc := mp4Find(stbl, "stsz"), mp4Find(stbl, "stsc")
	if len(stsz) < 12 || len(stsc) < 8 || len(chunks) == 0 {
		return errMP4
	}
	m.fixed = u32(stsz[4:])
	if m.fixed > maxAUSize {
		return errMP4
	}
	count := min(int64(u32(stsz[8:])), mp4MaxSamples)
	if m.fixed == 0 {
		count = min(count, int64(len(stsz)-12)/4) // what the size table holds
	}
	if m.length > 0 { // every sample takes a byte of the file at least
		count = min(count, m.length/int64(max(m.fixed, 1)))
	}
	// The chunks' sample counts, entry by entry.
	entries := int(u32(stsc[4:]))
	var runs []mp4Run
	held := int64(0)
	for e := 0; e < entries && 8+12*e+12 <= len(stsc); e++ {
		first := int64(u32(stsc[8+12*e:])) - 1
		per := int64(u32(stsc[8+12*e+4:]))
		last := int64(len(chunks))
		if e+1 < entries && 8+12*(e+1)+4 <= len(stsc) {
			last = int64(u32(stsc[8+12*(e+1):])) - 1
		}
		if first < 0 || first >= int64(len(chunks)) || last <= first || last > int64(len(chunks)) {
			return errMP4
		}
		runs = append(runs, mp4Run{int(first), int(last), int(min(per, count)), held})
		held += (last - first) * min(per, count)
		if held >= count {
			break
		}
	}
	count = min(count, held)
	m.n, m.chunks, m.runs = int(count), chunks, runs
	if m.fixed != 0 {
		// A fixed size: each offset is computed when read (offset), so a count the bytes
		// received cannot hold (a download of unknown size) allocates nothing.
		return nil
	}
	// Sizes of their own: as many as the size table holds, an offset each.
	m.offsets = make([]int64, 0, count)
	m.sizes = make([]uint32, count)
	for i := range m.sizes {
		if m.sizes[i] = u32(stsz[12+4*i:]); m.sizes[i] > maxAUSize {
			return errMP4
		}
	}
	for _, r := range runs {
		for c := r.first; c < r.last && int64(len(m.offsets)) < count; c++ {
			off := chunks[c]
			for k := 0; k < r.per && int64(len(m.offsets)) < count; k++ {
				m.offsets = append(m.offsets, off)
				off += int64(m.size(len(m.offsets) - 1))
			}
		}
	}
	return nil
}

func (m *progressiveMP4) count() int { return m.n }

// offset is where sample i starts: from the table, or with a fixed size from its run (the run
// holding it, then its chunk and its place in the chunk).
func (m *progressiveMP4) offset(i int) int64 {
	if m.offsets != nil {
		return m.offsets[i]
	}
	j := sort.Search(len(m.runs), func(j int) bool { return m.runs[j].base > int64(i) }) - 1
	r := m.runs[j]
	rel := int64(i) - r.base
	return m.chunks[r.first+int(rel/int64(r.per))] + rel%int64(r.per)*int64(m.fixed)
}

func (m *progressiveMP4) size(i int) uint32 {
	if m.sizes == nil {
		return m.fixed
	}
	return m.sizes[i]
}

// sample reads access unit i; the bytes are valid until the next call.
func (m *progressiveMP4) sample(i int) ([]byte, error) {
	if i >= m.n {
		return nil, io.EOF
	}
	if _, err := m.r.Seek(m.offset(i), io.SeekStart); err != nil {
		return nil, err
	}
	m.buf = growBytes(m.buf, int(m.size(i)))
	if _, err := io.ReadFull(m.r, m.buf); err != nil {
		return nil, err
	}
	return m.buf, nil
}
