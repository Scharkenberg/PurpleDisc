package audio

import (
	"errors"
	"io"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio/aac"
)

// m4aStream decodes AAC in a progressive MP4/M4A file (a podcast episode, or a station served
// that way): access units with the esds configuration given to the decoder, so explicit SBR
// and PS signalling is read as the file states it. A seek resets the decoder at the target's
// access unit, a few units early for its delay, and drops the samples before the target.
type m4aStream struct {
	m      *progressiveMP4
	dec    *aac.Decoder
	next   int     // the access unit to decode next
	perAU  int64   // stereo frames each access unit decodes to (2048 with SBR)
	drop   int64   // PCM bytes still to drop after a seek
	pcm    []int16 // the decoder's output, reused
	out    []byte
	stereo []byte
}

const m4aPreroll = 2 // access units decoded before a seek target, for the decoder's delay

func newM4AStream(r io.ReadSeeker) (*m4aStream, error) {
	m, err := newProgressiveMP4(r)
	if err != nil {
		return nil, err
	}
	d := newAAC()
	if err := d.InitConfig(m.asc.raw); err != nil {
		d.Close()
		return nil, err
	}
	s := &m4aStream{m: m, dec: d, pcm: make([]int16, aac.MaxSamples)}
	// The first unit that decodes to samples tells the rate and the samples per unit.
	for s.perAU == 0 {
		if err := s.decode(); err != nil {
			d.Close()
			if err == io.EOF {
				err = errMP4
			}
			return nil, err
		}
	}
	return s, nil
}

// decode decodes the next access unit into s.out.
func (s *m4aStream) decode() error {
	for {
		au, err := s.m.sample(s.next)
		if err != nil {
			return err
		}
		s.next++
		pcm, err := s.dec.Decode(au, s.pcm)
		if err != nil || len(pcm) == 0 {
			continue // a unit that fails, or the decoder's delay
		}
		ch := s.dec.Channels()
		if s.perAU == 0 {
			s.perAU = int64(len(pcm) / ch)
		}
		pos := s.dec.Positions()
		s.out = toStereo(s.stereo, pcm, ch, pos)
		if !stereoAsIs(ch, pos) {
			s.stereo = s.out // mixed into s.stereo: kept for the next frame
		}
		return nil
	}
}

func (s *m4aStream) SampleRate() int { return s.dec.Rate() }

// Profile names what the file decodes as: "AAC-LC", "HE-AAC", "HE-AAC v2"; what its esds
// signals explicitly, else what the decoder found.
func (s *m4aStream) Profile() string { return aacProfile(s.m.asc.ext, s.dec) }

// DurationMS is the file's length from its sample count.
func (s *m4aStream) DurationMS() int64 {
	return int64(s.m.count()) * s.perAU * 1000 / int64(s.dec.Rate())
}

func (s *m4aStream) Read(p []byte) (int, error) {
	for {
		if len(s.out) == 0 {
			if err := s.decode(); err != nil {
				return 0, err
			}
		}
		if s.drop > 0 {
			d := min(int64(len(s.out)), s.drop)
			s.out, s.drop = s.out[d:], s.drop-d
			continue
		}
		n := copy(p, s.out)
		s.out = s.out[n:]
		return n, nil
	}
}

var errM4ASeek = errors.New("m4a: seek past the end")

// Seek moves to a PCM byte offset from the start.
func (s *m4aStream) Seek(off int64, whence int) (int64, error) {
	if whence != io.SeekStart || off < 0 {
		return 0, errors.New("m4a: unsupported seek")
	}
	frame := off / 4
	au := frame / s.perAU
	if au >= int64(s.m.count()) {
		return 0, errM4ASeek
	}
	start := max(0, au-m4aPreroll)
	s.dec.PostSeekReset(start)
	s.next, s.out = int(start), nil
	s.drop = (frame - start*s.perAU) * 4
	return off, nil
}

// Close frees the decoder.
func (s *m4aStream) Close() { s.dec.Close() }
