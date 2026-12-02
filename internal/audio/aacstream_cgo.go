package audio

import (
	"encoding/binary"
	"errors"
	"io"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio/aac"
)

// aacMaxBadFrames ends a stream that sends nothing but frames that fail to decode.
const aacMaxBadFrames = 200

// aacStream decodes a live AAC stream (LC, HE-AAC v1 and v2) to stereo s16 at the stream's
// output rate: twice the core's with SBR, stereo from a mono core with PS. Its input is ADTS,
// or access units with their configuration (auReader: fragmented MP4 from HLS, whose esds
// signals SBR and PS explicitly). A frame that fails to decode is skipped; a change of the
// stream's form (rate, channels, object type, configuration: an ad break) closes the decoder
// and opens a new one on the same connection, and a change of the output rate is reported
// once with errFormatChange (formatWatch).
type aacStream struct {
	ar     *adtsReader // ADTS input, or
	au     *auReader   // access units with their configuration
	dec    *aac.Decoder
	form   adtsHeader // the ADTS frames the decoder was opened for
	ext    int        // SBR (5) or PS (29) signalled by the configuration record
	watch  formatWatch
	pcm    []int16 // the decoder's output, reused
	out    []byte  // stereo PCM still to read
	stereo []byte
	bad    int
}

// newAAC opens an AAC decoder; tests count what it opens.
var newAAC = aac.New

func newAACStream(r io.Reader) (*aacStream, error) {
	s := &aacStream{pcm: make([]int16, aac.MaxSamples)}
	if hasAUMagic(r) {
		s.au = &auReader{r: r}
	} else {
		s.ar = newADTSReader(r)
	}
	// The output rate is known from the first frame that decodes to samples.
	for s.watch.rate == 0 {
		if err := s.next(); err != nil {
			s.close()
			if err == io.EOF {
				err = errADTSLost
			}
			return nil, err
		}
	}
	return s, nil
}

// reopen closes the decoder and opens another, set up from cfg when the input is access
// units.
func (s *aacStream) reopen(cfg []byte) error {
	s.close()
	d := newAAC()
	if cfg != nil {
		if err := d.InitConfig(cfg); err != nil {
			d.Close()
			return err
		}
	}
	s.dec = d
	return nil
}

func (s *aacStream) close() {
	if s.dec != nil {
		s.dec.Close()
		s.dec = nil
	}
}

func (s *aacStream) SampleRate() int { return s.watch.rate }

// frame reads the next frame, opening a decoder for it when its form changed; nil for a
// configuration record.
func (s *aacStream) frame() ([]byte, error) {
	if s.au != nil {
		f, cfg, err := s.au.next()
		if err == nil && cfg != nil {
			c, _ := parseASC(cfg)
			s.ext = c.ext
			err = s.reopen(cfg)
		}
		if err == nil && f != nil && s.dec == nil {
			err = errAURecord
		}
		return f, err
	}
	f, h, err := s.ar.next()
	if err != nil {
		return nil, err
	}
	if s.dec == nil || h.sfi != s.form.sfi || h.channels != s.form.channels || h.aot != s.form.aot {
		if err := s.reopen(nil); err != nil {
			return nil, err
		}
		s.form = h
	}
	return f, nil
}

// next decodes frames until one gives samples (into s.out).
func (s *aacStream) next() error {
	for {
		f, err := s.frame()
		if err != nil {
			return err
		}
		if f == nil {
			continue // a configuration record
		}
		pcm, err := s.dec.Decode(f, s.pcm)
		if err != nil {
			if s.bad++; s.bad > aacMaxBadFrames {
				return err
			}
			continue
		}
		s.bad = 0
		if len(pcm) == 0 {
			continue // the decoder's delay
		}
		s.watch.saw(s.dec.Rate())
		ch := s.dec.Channels()
		pos := s.dec.Positions()
		s.out = toStereo(s.stereo, pcm, ch, pos)
		if !stereoAsIs(ch, pos) {
			s.stereo = s.out // mixed into s.stereo: kept for the next frame
		}
		return nil
	}
}

func (s *aacStream) Read(p []byte) (int, error) {
	for len(s.out) == 0 {
		if err := s.next(); err != nil {
			s.close()
			return 0, err
		}
	}
	if err := s.watch.take(); err != nil {
		return 0, err // the new rate's samples wait for the caller's new resampler
	}
	n := copy(p, s.out)
	s.out = s.out[n:]
	return n, nil
}

// Seek is refused: a live stream has no position to go to.
func (s *aacStream) Seek(int64, int) (int64, error) { return 0, errAACSeek }

var errAACSeek = errors.New("aac: a live stream does not seek")

// Profile names the stream as it decodes: "HE-AAC v2" (PS), "HE-AAC" (SBR), "AAC-LC".
func (s *aacStream) Profile() string { return aacProfile(s.ext, s.dec) }

// aacProfile is what a configuration signals explicitly (ext 29 or 5), else what the decoder
// found in the stream.
func aacProfile(ext int, d *aac.Decoder) string {
	switch {
	case ext == 29:
		return "HE-AAC v2"
	case ext == 5:
		return "HE-AAC"
	case d == nil:
		return ""
	case d.PS():
		return "HE-AAC v2"
	case d.SBR():
		return "HE-AAC"
	}
	return "AAC-LC"
}

// auMagic starts a configuration record: "PDAU", a 16-bit length, the AudioSpecificConfig.
// An access-unit record is its 16-bit length (below 0x2000: an access unit is at most 6144
// bits a channel) and its bytes, so a record's first byte tells which it is.
const auMagic = "PDAU"

// appendAUConfig and appendAU write the records an access-unit stream is made of.
func appendAUConfig(dst, asc []byte) []byte {
	dst = append(dst, auMagic...)
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(asc)))
	return append(dst, asc...)
}

func appendAU(dst, au []byte) []byte {
	dst = binary.BigEndian.AppendUint16(dst, uint16(len(au)))
	return append(dst, au...)
}

// hasAUMagic tells an access-unit stream by its first record, which a prefixReader holds.
func hasAUMagic(r io.Reader) bool {
	p, ok := r.(*prefixReader)
	return ok && len(p.head) >= len(auMagic) && string(p.head[:len(auMagic)]) == auMagic
}

// auReader reads access-unit records.
type auReader struct {
	r   io.Reader
	hdr [4]byte
	buf []byte
}

var errAURecord = errors.New("aac: a broken access-unit record")

// next returns an access unit, or (nil, cfg) for a configuration record.
func (a *auReader) next() (frame, cfg []byte, err error) {
	if _, err := io.ReadFull(a.r, a.hdr[:2]); err != nil {
		return nil, nil, err
	}
	n := int(binary.BigEndian.Uint16(a.hdr[:2]))
	isCfg := a.hdr[0] == auMagic[0] && a.hdr[1] == auMagic[1]
	if isCfg {
		if _, err := io.ReadFull(a.r, a.hdr[:4]); err != nil {
			return nil, nil, err
		}
		if string(a.hdr[:2]) != auMagic[2:] {
			return nil, nil, errAURecord
		}
		n = int(binary.BigEndian.Uint16(a.hdr[2:4]))
	} else if n == 0 || n >= 0x2000 {
		return nil, nil, errAURecord
	}
	a.buf = growBytes(a.buf, n)
	if _, err := io.ReadFull(a.r, a.buf); err != nil {
		return nil, nil, err
	}
	if isCfg {
		return nil, append([]byte(nil), a.buf...), nil
	}
	return a.buf, nil, nil
}
