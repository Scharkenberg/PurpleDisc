//go:build windows

package main

import (
	"unicode/utf16"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

var (
	procOpenClipboard    = user32.NewProc("OpenClipboard")
	procEmptyClipboard   = user32.NewProc("EmptyClipboard")
	procSetClipboardData = user32.NewProc("SetClipboardData")
	procCloseClipboard   = user32.NewProc("CloseClipboard")
	procGlobalAlloc      = kernel32.NewProc("GlobalAlloc")
	procGlobalLock       = kernel32.NewProc("GlobalLock")
	procGlobalUnlock     = kernel32.NewProc("GlobalUnlock")
	procGlobalFree       = kernel32.NewProc("GlobalFree")
	procRtlMoveMemory    = kernel32.NewProc("RtlMoveMemory")
)

// setClipboard puts s on the clipboard as Unicode text.
func (a *app) setClipboard(s string) bool {
	u := append(utf16.Encode([]rune(s)), 0) // a NUL in s ends the text, never a panic
	size := uintptr(len(u) * 2)
	h, _, _ := procGlobalAlloc.Call(0x0002, size) // GMEM_MOVEABLE
	if h == 0 {
		return false
	}
	p, _, _ := procGlobalLock.Call(h)
	if p == 0 {
		procGlobalFree.Call(h)
		return false
	}
	procRtlMoveMemory.Call(p, uintptr(unsafe.Pointer(&u[0])), size)
	procGlobalUnlock.Call(h)
	if r, _, _ := procOpenClipboard.Call(a.hwnd); r == 0 {
		procGlobalFree.Call(h)
		return false
	}
	defer procCloseClipboard.Call()
	procEmptyClipboard.Call()
	if r, _, _ := procSetClipboardData.Call(13, h); r == 0 { // CF_UNICODETEXT; the clipboard owns h from here
		procGlobalFree.Call(h)
		return false
	}
	return true
}

// copyLink copies the selected row's deezer.com link and says so in the status line.
func (a *app) copyLink() {
	i := a.selected()
	if i < 0 || i >= len(a.rows) {
		return
	}
	kind, id := item(a.rows[i])
	if kind == "" {
		return
	}
	link := engine.ItemShareURL(kind, id)
	if link == "" {
		return
	}
	if a.setClipboard(link) {
		a.announce(i18n.T("Link copied."))
	} else {
		a.announce(i18n.T("Could not copy the link."))
	}
}
