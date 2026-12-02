package pictures

import (
	"fmt"
	"image"
	"math"
	"strconv"
)

// RGB is an sRGB color.
type RGB [3]uint8

// ParseRGB reads "#rrggbb".
func ParseRGB(s string) (RGB, bool) {
	if len(s) != 7 || s[0] != '#' {
		return RGB{}, false
	}
	v, err := strconv.ParseUint(s[1:], 16, 32)
	if err != nil {
		return RGB{}, false
	}
	return RGB{uint8(v >> 16), uint8(v >> 8), uint8(v)}, true
}

func (c RGB) String() string { return fmt.Sprintf("#%02x%02x%02x", c[0], c[1], c[2]) }

// Mix is a moved toward b by t (0 to 1).
func Mix(a, b RGB, t float64) RGB {
	var m RGB
	for k := range m {
		m[k] = uint8(float64(a[k]) + (float64(b[k])-float64(a[k]))*t + 0.5)
	}
	return m
}

// Tint is a cover's dominant color as "#rrggbb".
type Tint struct {
	Color string `json:"color"`
}

// TintOf finds img's dominant color: pixels go into 512 boxes (3 bits a channel), each
// weighing 0.2 plus its saturation times its value, so a vivid area outweighs a larger
// gray one; the heaviest box's weighted mean is the color.
func TintOf(img image.Image) Tint {
	var w [512]float64
	var sum [512][3]float64
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r16, g16, b16, _ := img.At(x, y).RGBA()
			r, g, bl := float64(r16>>8), float64(g16>>8), float64(b16>>8)
			// Saturation times value is the chroma.
			weight := 0.2 + (max(r, g, bl)-min(r, g, bl))/255
			i := int(r)>>5<<6 | int(g)>>5<<3 | int(bl)>>5
			w[i] += weight
			sum[i][0] += r * weight
			sum[i][1] += g * weight
			sum[i][2] += bl * weight
		}
	}
	best := 0
	for i := range w {
		if w[i] > w[best] {
			best = i
		}
	}
	if w[best] == 0 {
		return Tint{Color: "#000000"}
	}
	var c RGB
	for k := range c {
		c[k] = uint8(sum[best][k]/w[best] + 0.5)
	}
	return Tint{Color: c.String()}
}

// WashAlpha is how much of tint may lie over surface while text keeps WCAG's 4.5:1 on the
// mix: at most 0.45, in steps of 0.05; 0 when even the least is too much.
func WashAlpha(tint, surface, text RGB) float64 {
	for a := 45; a > 0; a -= 5 {
		if contrast(Mix(surface, tint, float64(a)/100), text) >= 4.5 {
			return float64(a) / 100
		}
	}
	return 0
}

func contrast(a, b RGB) float64 {
	la, lb := luminance(a), luminance(b)
	return (max(la, lb) + 0.05) / (min(la, lb) + 0.05)
}

// luminance is WCAG's relative luminance of an sRGB color.
func luminance(c RGB) float64 {
	lin := func(v uint8) float64 {
		s := float64(v) / 255
		if s <= 0.04045 {
			return s / 12.92
		}
		return math.Pow((s+0.055)/1.055, 2.4)
	}
	return 0.2126*lin(c[0]) + 0.7152*lin(c[1]) + 0.0722*lin(c[2])
}
