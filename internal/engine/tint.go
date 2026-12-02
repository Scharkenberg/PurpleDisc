package engine

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"regexp"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/pictures"
)

// tintCDNSize is the size in a Deezer CDN picture's URL ("/500x500-").
var tintCDNSize = regexp.MustCompile(`/\d+x\d+-`)

// tints keeps each cover's tint for the session; a full map starts over.
var tints struct {
	sync.Mutex
	m map[string]pictures.Tint
}

const maxTints = 1024

// Wash is a cover's color and how much of it may lie over a surface (0 to 0.45).
type Wash struct {
	Color string  `json:"color"`
	Alpha float64 `json:"alpha"`
}

// CoverWash is url's cover color and the most of it that may lie over surface while text
// ("#rrggbb" both) keeps a contrast of 4.5:1 on the mix.
func CoverWash(url, surface, text string) (Wash, error) {
	s, ok1 := pictures.ParseRGB(surface)
	tx, ok2 := pictures.ParseRGB(text)
	if !ok1 || !ok2 {
		return Wash{}, fmt.Errorf("surface and text must be #rrggbb")
	}
	t, err := CoverTint(url)
	if err != nil {
		return Wash{}, err
	}
	c, _ := pictures.ParseRGB(t.Color)
	return Wash{Color: t.Color, Alpha: pictures.WashAlpha(c, s, tx)}, nil
}

// CoverTint is the dominant color of url's cover, read from the CDN's 56 px copy, which
// the picture cache keeps (offline too).
func CoverTint(url string) (pictures.Tint, error) {
	small := tintCDNSize.ReplaceAllString(url, "/56x56-")
	tints.Lock()
	t, ok := tints.m[small]
	tints.Unlock()
	if ok {
		return t, nil
	}
	b, err := Fetch(small)
	if err != nil {
		return pictures.Tint{}, err
	}
	img, _, err := image.Decode(bytes.NewReader(b))
	if err != nil {
		return pictures.Tint{}, err
	}
	t = pictures.TintOf(img)
	tints.Lock()
	if tints.m == nil || len(tints.m) >= maxTints {
		tints.m = make(map[string]pictures.Tint)
	}
	tints.m[small] = t
	tints.Unlock()
	return t, nil
}
