//go:build windows

package main

import (
	"syscall"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/pictures"
	"golang.org/x/sys/windows"
)

// The window's taskbar button (ITaskbarList3 by its method table): Previous, Play/Pause and
// Next under its thumbnail, clicked as WM_COMMAND with THBN_CLICKED, and the running
// download's progress across it. And the playing cover's color behind the status lines.

const (
	thbnClicked = 0x1800
	idThumbPrev = 950
	idThumbPlay = 951
	idThumbNext = 952
	// ITaskbarList3's methods after IUnknown's three.
	tbHrInit           = 3
	tbSetProgressValue = 9
	tbSetProgressState = 10
	tbThumbBarAdd      = 15
	tbThumbBarUpdate   = 16
)

var (
	procRegisterWindowMessage = user32.NewProc("RegisterWindowMessageW")
	procCreateIconIndirect    = user32.NewProc("CreateIconIndirect")
	procCreateCompatibleDC    = gdi32.NewProc("CreateCompatibleDC")
	procDeleteDC              = gdi32.NewProc("DeleteDC")
	procCreateBitmap          = gdi32.NewProc("CreateBitmap")
	procCreateFontW           = gdi32.NewProc("CreateFontW")
	procGdiFlush              = gdi32.NewProc("GdiFlush")
	wmTaskbarCreated          uint32
)

type thumbButton struct {
	Mask, ID, Bitmap uint32
	Icon             uintptr
	Tip              [260]uint16
	Flags            uint32
}

func init() {
	name, _ := syscall.UTF16PtrFromString("TaskbarButtonCreated")
	r, _, _ := procRegisterWindowMessage.Call(uintptr(unsafe.Pointer(name)))
	wmTaskbarCreated = uint32(r)
}

// taskbarCall calls method m of the taskbar list with args.
func (a *app) taskbarCall(m int, args ...uintptr) {
	object := *(**[1]*[17]uintptr)(unsafe.Pointer(&a.taskbar)) // a COM object starts with its method table
	syscall.SyscallN(object[0][m], append([]uintptr{a.taskbar}, args...)...)
}

// taskbarCreated adds the thumbnail buttons, once per taskbar button (again after Explorer
// restarts).
func (a *app) taskbarCreated() {
	if a.thumbIcons == nil {
		a.thumbIcons = map[string]uintptr{}
	}
	if a.taskbar == 0 {
		clsid := windows.GUID{Data1: 0x56fdf344, Data2: 0xfd6d, Data3: 0x11d0, Data4: [8]byte{0x95, 0x8a, 0x00, 0x60, 0x97, 0xc9, 0xa0, 0x90}}
		iid := windows.GUID{Data1: 0xea1afb91, Data2: 0x9e28, Data3: 0x4b86, Data4: [8]byte{0x90, 0xe9, 0x9e, 0x9f, 0x8a, 0x5e, 0xef, 0xaf}}
		if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&a.taskbar))); hr != 0 {
			a.taskbar = 0
			return
		}
		a.taskbarCall(tbHrInit)
	}
	for _, g := range []string{"", "", "", ""} {
		if a.thumbIcons[g] == 0 {
			a.thumbIcons[g] = a.glyphIcon(g)
		}
	}
	b := [3]thumbButton{
		a.thumbButton(idThumbPrev, "", "Previous"),
		a.thumbButton(idThumbPlay, a.playGlyph(), a.playTip()),
		a.thumbButton(idThumbNext, "", "Next"),
	}
	a.taskbarCall(tbThumbBarAdd, a.hwnd, 3, uintptr(unsafe.Pointer(&b[0])))
}

func (a *app) playTip() string {
	if a.thumbPlaying {
		return "Pause"
	}
	return "Play"
}

func (a *app) playGlyph() string {
	if a.thumbPlaying {
		return ""
	}
	return ""
}

func (a *app) thumbButton(id int, glyph, tip string) thumbButton {
	b := thumbButton{Mask: 0x2 | 0x4 | 0x8, ID: uint32(id), Icon: a.thumbIcons[glyph]} // THB_ICON | THB_TOOLTIP | THB_FLAGS
	t, _ := syscall.UTF16FromString(i18n.T(tip))
	copy(b.Tip[:259], t)
	return b
}

// updateThumbPlay shows Pause while playing, else Play.
func (a *app) updateThumbPlay(playing bool) {
	if a.taskbar == 0 || playing == a.thumbPlaying {
		return
	}
	a.thumbPlaying = playing
	b := a.thumbButton(idThumbPlay, a.playGlyph(), a.playTip())
	a.taskbarCall(tbThumbBarUpdate, a.hwnd, 1, uintptr(unsafe.Pointer(&b)))
}

// thumbCommand runs a thumbnail button's click.
func (a *app) thumbCommand(id int) {
	switch id {
	case idThumbPrev: // the bar's Previous and Next, which step the queue or an episode list
		a.command(idPrev)
	case idThumbPlay:
		a.command(idPlayPause)
	case idThumbNext:
		a.command(idNext)
	}
}

// taskbarProgress shows done of total across the taskbar button; total 0 clears it.
func (a *app) taskbarProgress(done, total int) {
	if a.taskbar == 0 {
		return
	}
	if total <= 0 {
		a.taskbarCall(tbSetProgressState, a.hwnd, 0) // TBPF_NOPROGRESS
		return
	}
	if unsafe.Sizeof(uintptr(0)) == 4 { // 386: each ULONGLONG goes as two words, low first
		a.taskbarCall(tbSetProgressValue, a.hwnd, uintptr(done), 0, uintptr(total), 0)
	} else {
		a.taskbarCall(tbSetProgressValue, a.hwnd, uintptr(done), uintptr(total))
	}
}

// glyphIcon draws a Segoe MDL2 Assets glyph white on a transparent 16-pixel icon.
func (a *app) glyphIcon(glyph string) uintptr {
	px := int32(16 * a.scale)
	info := struct {
		Size                   uint32
		Width, Height          int32
		Planes, BitCount       uint16
		Compression, SizeImage uint32
		XPels, YPels           int32
		Used, Important        uint32
	}{Width: px, Height: -px, Planes: 1, BitCount: 32}
	info.Size = uint32(unsafe.Sizeof(info))
	dc, _, _ := procCreateCompatibleDC.Call(0)
	var bits unsafe.Pointer
	dib, _, _ := procCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&info)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if dib == 0 {
		procDeleteDC.Call(dc)
		return 0
	}
	old, _, _ := procSelectObject.Call(dc, dib)
	face, _ := syscall.UTF16PtrFromString("Segoe MDL2 Assets")
	font, _, _ := procCreateFontW.Call(uintptr(-px), 0, 0, 0, 400, 0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(face)))
	oldFont, _, _ := procSelectObject.Call(dc, font)
	procSetBkMode.Call(dc, 1)
	procSetTextColor.Call(dc, 0xffffff)
	r := rect{Right: px, Bottom: px}
	text, _ := syscall.UTF16FromString(glyph)
	procDrawText.Call(dc, uintptr(unsafe.Pointer(&text[0])), uintptr(len(text)-1), uintptr(unsafe.Pointer(&r)), 0x1|0x4|0x20) // DT_CENTER | DT_VCENTER | DT_SINGLELINE
	procGdiFlush.Call()
	// The glyph drawn white on black: its brightness is its alpha (premultiplied white).
	pix := unsafe.Slice((*uint32)(bits), int(px*px))
	for i, p := range pix {
		v := p & 0xff
		pix[i] = v<<24 | v<<16 | v<<8 | v
	}
	procSelectObject.Call(dc, oldFont)
	procDeleteObject.Call(font)
	procSelectObject.Call(dc, old)
	procDeleteDC.Call(dc)
	mask, _, _ := procCreateBitmap.Call(uintptr(px), uintptr(px), 1, 1, 0)
	ii := struct {
		Icon        int32
		X, Y        uint32
		Mask, Color uintptr
	}{Icon: 1, Mask: mask, Color: dib}
	icon, _, _ := procCreateIconIndirect.Call(uintptr(unsafe.Pointer(&ii)))
	procDeleteObject.Call(mask)
	procDeleteObject.Call(dib)
	return icon
}

// tintStatus reads url's color off the UI thread and lays it behind the status lines.
func (a *app) tintStatus(url string) {
	if url == "" || a.highContrast {
		a.setStatusTint(nil)
		return
	}
	go func() {
		t, err := engine.CoverTint(url)
		c, ok := pictures.ParseRGB(t.Color)
		a.dispatch(func() {
			if url == a.nowArt && err == nil && ok {
				a.setStatusTint(&c)
			} else if url == a.nowArt {
				a.setStatusTint(nil)
			}
		})
	}()
}

// glassBrush is the status band's material, as the other apps' plates have it: base under a
// sheen falling from the top, a hairline lit along the top edge and a fine grain, as a pattern
// one tile wide and the band's height (0 before the band is laid out).
func (a *app) glassBrush(base pictures.RGB) uintptr {
	h := int(a.band.Bottom - a.band.Top)
	if h <= 0 {
		return 0
	}
	const w = 128
	px := make([]uint32, w*h) // 0x00RRGGBB, top-down
	seed := uint32(7)
	rim := int(max(1, a.scale))
	for y := range h {
		light := 0.0 // the sheen: up to glassSheen at the top, gone halfway down
		if f := float64(y) / float64(h); f < 0.5 {
			light = (0.5 - f) / 0.5 * glassSheen
		}
		if y < rim {
			light = glassRim
		}
		for x := range w {
			seed = seed*1664525 + 1013904223
			grain := (float64(seed>>24)/255 - 0.5) * glassGrain
			ch := func(v uint8) uint32 {
				f := float64(v) / 255
				f = min(1, max(0, f+(1-f)*light+grain))
				return uint32(f*255 + 0.5)
			}
			px[y*w+x] = ch(base[0])<<16 | ch(base[1])<<8 | ch(base[2])
		}
	}
	bmp, _, _ := procCreateBitmap.Call(w, uintptr(h), 1, 32, uintptr(unsafe.Pointer(&px[0])))
	brush, _, _ := procCreatePattern.Call(bmp)
	procDeleteObject.Call(bmp) // the brush keeps its own copy
	return brush
}

// The band's glass: the sheen's and the rim's share of white, the grain's spread.
const glassSheen, glassRim, glassGrain = 0.07, 0.16, 0.035

// setStatusTint mixes tint (nil for none) into the window's color as far as the status
// text keeps a contrast of 4.5:1, lays it as the band's glass, and repaints the status band.
func (a *app) setStatusTint(tint *pictures.RGB) {
	if a.hwnd == 0 {
		return
	}
	a.statusTint = tint
	if a.statusBrush != 0 {
		procDeleteObject.Call(a.statusBrush)
		a.statusBrush = 0
	}
	if !a.highContrast {
		back, text := uint32(0x202020), uint32(0xf0f0f0) // COLORREF, 0x00BBGGRR
		if !a.dark {
			b, _, _ := procGetSysColor.Call(5) // COLOR_WINDOW
			t, _, _ := procGetSysColor.Call(8) // COLOR_WINDOWTEXT
			back, text = uint32(b), uint32(t)
		}
		base := rgbOf(back)
		if tint != nil {
			if alpha := pictures.WashAlpha(*tint, base, rgbOf(text)); alpha > 0 {
				base = pictures.Mix(base, *tint, alpha)
			}
		}
		a.statusBrush = a.glassBrush(base)
	}
	procInvalidateRect.Call(a.hwnd, uintptr(unsafe.Pointer(&a.band)), 1)
	procInvalidateRect.Call(a.status, 0, 1)
	procInvalidateRect.Call(a.trackLabel, 0, 1)
}

func rgbOf(c uint32) pictures.RGB { return pictures.RGB{uint8(c), uint8(c >> 8), uint8(c >> 16)} }
