package pictures

import (
	"image"
	"image/color"
	"testing"
)

// cover is a 56 px picture of a's color with its first n of 56 rows in b's.
func cover(a, b color.RGBA, n int) image.Image {
	img := image.NewRGBA(image.Rect(0, 0, 56, 56))
	for y := range 56 {
		for x := range 56 {
			if y < n {
				img.Set(x, y, b)
			} else {
				img.Set(x, y, a)
			}
		}
	}
	return img
}

func TestTintOf(t *testing.T) {
	gray := color.RGBA{0x80, 0x80, 0x80, 0xff}
	for _, c := range []struct {
		name string
		img  image.Image
		want string
	}{
		{"blue", cover(color.RGBA{0x33, 0x66, 0xcc, 0xff}, gray, 0), "#3366cc"},
		{"yellow", cover(color.RGBA{0xff, 0xdd, 0x00, 0xff}, gray, 0), "#ffdd00"},
		{"black", cover(color.RGBA{0, 0, 0, 0xff}, gray, 0), "#000000"},
		{"white", cover(color.RGBA{0xff, 0xff, 0xff, 0xff}, gray, 0), "#ffffff"},
		// A red third outweighs two thirds of gray.
		{"red over gray", cover(gray, color.RGBA{0xe0, 0x10, 0x10, 0xff}, 19), "#e01010"},
		// A thin red line does not.
		{"gray with a line", cover(gray, color.RGBA{0xe0, 0x10, 0x10, 0xff}, 2), "#808080"},
	} {
		if got := TintOf(c.img).Color; got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

// A wash keeps the text at 4.5:1 on a light and a dark cover in both themes, and is as strong
// as that allows.
func TestWashAlphaKeepsContrast(t *testing.T) {
	for _, c := range []struct{ tint, surface, text RGB }{
		{RGB{0xf0, 0xf0, 0xf0}, RGB{0x20, 0x20, 0x20}, RGB{0xf0, 0xf0, 0xf0}}, // a white cover, dark theme
		{RGB{0xff, 0xdd, 0x00}, RGB{0x20, 0x20, 0x20}, RGB{0xf0, 0xf0, 0xf0}}, // yellow, dark
		{RGB{0x10, 0x10, 0x10}, RGB{0xff, 0xff, 0xff}, RGB{0, 0, 0}},          // a black cover, light theme
		{RGB{0x33, 0x66, 0xcc}, RGB{0xff, 0xff, 0xff}, RGB{0, 0, 0}},          // blue, light
		{RGB{0x33, 0x66, 0xcc}, RGB{0x0b, 0x07, 0x0f}, RGB{0xff, 0xff, 0xff}}, // blue, dark
	} {
		a := WashAlpha(c.tint, c.surface, c.text)
		if r := contrast(Mix(c.surface, c.tint, a), c.text); r < 4.5 {
			t.Errorf("%v on %v: alpha %.2f, contrast %.2f", c.tint, c.surface, a, r)
		}
		if a < 0.45 && contrast(Mix(c.surface, c.tint, a+0.05), c.text) >= 4.5 {
			t.Errorf("%v on %v: alpha %.2f where %.2f keeps 4.5:1", c.tint, c.surface, a, a+0.05)
		}
	}
	if a := WashAlpha(RGB{0xf0, 0xf0, 0xf0}, RGB{0xff, 0xff, 0xff}, RGB{0xf0, 0xf0, 0xf0}); a != 0 {
		t.Errorf("an unreadable wash kept alpha %.2f", a)
	}
}

func TestParseRGB(t *testing.T) {
	if c, ok := ParseRGB("#3366cc"); !ok || c != (RGB{0x33, 0x66, 0xcc}) || c.String() != "#3366cc" {
		t.Errorf("got %v, %v", c, ok)
	}
	for _, s := range []string{"", "3366cc", "#3366c", "#3366cg", "#3366cc00"} {
		if _, ok := ParseRGB(s); ok {
			t.Errorf("%q parsed", s)
		}
	}
}

// ycbcrCover is a 500 px JPEG-shaped picture (YCbCr 4:2:0, as image.Decode gives a cover).
func ycbcrCover() image.Image {
	img := image.NewYCbCr(image.Rect(0, 0, 500, 500), image.YCbCrSubsampleRatio420)
	for i := range img.Y {
		img.Y[i] = uint8(i * 7)
	}
	for i := range img.Cb {
		img.Cb[i], img.Cr[i] = uint8(i*3), uint8(i*5)
	}
	return img
}

// A 500 px cover's tint: no allocation per pixel.
func BenchmarkTintOf(b *testing.B) {
	img := ycbcrCover()
	b.ReportAllocs()
	for b.Loop() {
		TintOf(img)
	}
}
