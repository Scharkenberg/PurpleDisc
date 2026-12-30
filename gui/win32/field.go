//go:build windows

package main

import (
	"net"
	"strconv"
	"strings"
	"syscall"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// endPrompt gives the field back to search when it was asking for something else, so
// what is typed next never goes to a prompt left open.
func (a *app) endPrompt() {
	if a.fieldInput == nil {
		return
	}
	a.fieldInput = nil
	setText(a.edit, "")
	procSendMessage.Call(a.edit, emSetPasswordChar, 0, 0) // Switch account's prompt masked it
	procInvalidateRect.Call(a.edit, 0, 1)
	a.setEditCue(i18n.T("Search Deezer…"))
}

func (a *app) setEditCue(text string) {
	p, _ := syscall.UTF16PtrFromString(text)
	procSendMessage.Call(a.edit, emSetCueBanner, 1, uintptr(unsafe.Pointer(p)))
}

func (a *app) text(hwnd uintptr) string {
	n, _, _ := procGetTextLength.Call(hwnd)
	b := make([]uint16, n+1)
	procGetWindowText.Call(hwnd, uintptr(unsafe.Pointer(&b[0])), uintptr(len(b)))
	return syscall.UTF16ToString(b)
}
func (a *app) query() string { return strings.TrimSpace(a.text(a.edit)) }
func (a *app) focusSearch()  { procSetFocus.Call(a.edit) }

// editSubclass centers the field's line vertically at the buttons' height. A
// single-line edit draws its text at the top of its client area, so the area is
// narrowed to the text's height (WM_NCCALCSIZE), and the bands above and below are
// painted as the field (WM_NCPAINT) and take clicks as the field (WM_NCHITTEST).
func (a *app) editSubclass(h uintptr, m uint32, wp, lp uintptr) uintptr {
	if m == 0x0085 { // WM_NCPAINT: everything outside the line is drawn here, framed at the field's edge
		var w, c rect
		procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&w)))
		procGetClientRect.Call(h, uintptr(unsafe.Pointer(&c)))
		procMapWindowPoints.Call(h, 0, uintptr(unsafe.Pointer(&c)), 2)
		W, H := w.Right-w.Left, w.Bottom-w.Top
		c = rect{c.Left - w.Left, c.Top - w.Top, c.Right - w.Left, c.Bottom - w.Top}
		dc, _, _ := procGetWindowDC.Call(h)
		for _, band := range []rect{{0, 0, W, c.Top}, {0, c.Bottom, W, H}, {0, c.Top, c.Left, c.Bottom}, {c.Right, c.Top, W, c.Bottom}} {
			procFillRect.Call(dc, uintptr(unsafe.Pointer(&band)), a.backgroundBrush)
		}
		frame, _, _ := procGetSysColor.Call(6) // COLOR_WINDOWFRAME, for high contrast
		if !a.highContrast {
			frame = 0x646464 // the themed field's border
			if a.dark {
				frame = 0x6e6e6e
			}
		}
		// Rounded as the buttons beside it (4 logical pixels); the corners outside are the window's.
		pen, _, _ := procCreatePen.Call(0, 1, frame)
		oldPen, _, _ := procSelectObject.Call(dc, pen)
		nullBrush, _, _ := procGetStockObject.Call(5) // NULL_BRUSH
		oldBrush, _, _ := procSelectObject.Call(dc, nullBrush)
		d := uintptr(8*a.scale + 0.5)
		procRoundRect.Call(dc, 0, 0, uintptr(W), uintptr(H), d, d)
		procSelectObject.Call(dc, oldBrush)
		procSelectObject.Call(dc, oldPen)
		procDeleteObject.Call(pen)
		procReleaseDC.Call(h, dc)
		return 0
	}
	r, _, _ := procDefSubclass.Call(h, uintptr(m), wp, lp)
	switch m {
	case 0x0083: // WM_NCCALCSIZE: the first rectangle is the client area either way
		c := *(**rect)(unsafe.Pointer(&lp))
		frame := int32(max(1, a.scale))
		inset := frame + int32(5*a.scale+0.5) // the text's margin from the frame
		c.Left, c.Right = c.Left+inset, c.Right-inset
		if pad := (int(c.Bottom-c.Top) - a.textH) / 2; a.textH > 0 && pad > int(frame) {
			c.Top, c.Bottom = c.Top+int32(pad), c.Bottom-int32(pad)
		} else {
			c.Top, c.Bottom = c.Top+frame, c.Bottom-frame
		}
	case 0x0084: // WM_NCHITTEST
		if r == 0 || r == 18 { // HTNOWHERE, HTBORDER
			return 1 // HTCLIENT
		}
	}
	return r
}

// keyDown reports whether virtual key vk is held now.
func keyDown(vk uintptr) bool {
	s, _, _ := procGetKeyState.Call(vk)
	return int16(s) < 0
}

// looksLikeAddress reports whether s is a device's address ("host:port", an IP, or a host
// name with a dot), not a search left in the field.
func looksLikeAddress(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	if _, port, err := net.SplitHostPort(s); err == nil {
		_, perr := strconv.Atoi(port)
		return perr == nil
	}
	return net.ParseIP(s) != nil || strings.Count(s, ".") >= 1 && !strings.HasSuffix(s, ".")
}
