//go:build windows

package main

// The notification-area icon: a click shows the window, its menu plays, pauses and skips, and
// while the window is minimized a new track says so in a notification.

import (
	"syscall"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

const (
	wmTray      = wmApp + 3
	idTrayShow  = 1100
	idTrayQuit  = 1101
	nimAdd      = 0
	nimModify   = 1
	nimDelete   = 2
	nifMessage  = 0x1
	nifIcon     = 0x2
	nifTip      = 0x4
	nifInfo     = 0x10
	wmLButtonUp = 0x0202
	wmRButtonUp = 0x0205
)

var (
	procShellNotifyIcon = syscall.NewLazyDLL("shell32.dll").NewProc("Shell_NotifyIconW")
	procGetCursorPos    = user32.NewProc("GetCursorPos")
)

// notifyIconData is NOTIFYICONDATAW (version 4 layout).
type notifyIconData struct {
	Size             uint32
	Wnd              uintptr
	ID               uint32
	Flags            uint32
	CallbackMessage  uint32
	Icon             uintptr
	Tip              [128]uint16
	State, StateMask uint32
	Info             [256]uint16
	Version          uint32
	InfoTitle        [64]uint16
	InfoFlags        uint32
	GUID             [16]byte
	BalloonIcon      uintptr
}

func (a *app) trayData(flags uint32) notifyIconData {
	d := notifyIconData{Wnd: a.hwnd, ID: 1, Flags: flags, CallbackMessage: wmTray, Icon: a.windowIcons[0]}
	d.Size = uint32(unsafe.Sizeof(d))
	copyUTF16(d.Tip[:], "Purple Disc")
	return d
}

// addTray puts the icon in the notification area (again, after Explorer restarts).
func (a *app) addTray() {
	d := a.trayData(nifMessage | nifIcon | nifTip)
	procShellNotifyIcon.Call(nimAdd, uintptr(unsafe.Pointer(&d)))
}

func (a *app) removeTray() {
	d := a.trayData(0)
	procShellNotifyIcon.Call(nimDelete, uintptr(unsafe.Pointer(&d)))
}

// trayTrack names the new track on the icon and, while the window is minimized, in a notification.
func (a *app) trayTrack(title, artist string) {
	flags := uint32(nifTip)
	d := a.trayData(flags)
	tip := title
	if artist != "" {
		tip += " — " + artist
	}
	copyUTF16(d.Tip[:], tip)
	if iconic, _, _ := procIsIconic.Call(a.hwnd); iconic != 0 && title != "" {
		d.Flags |= nifInfo
		copyUTF16(d.InfoTitle[:], title)
		copyUTF16(d.Info[:], artist)
	}
	procShellNotifyIcon.Call(nimModify, uintptr(unsafe.Pointer(&d)))
}

// trayMessage handles the icon's clicks: show the window, or its menu.
func (a *app) trayMessage(lp uintptr) {
	switch uint32(lp & 0xffff) {
	case wmLButtonUp:
		procShowWindow.Call(a.hwnd, 9) // SW_RESTORE
		procSetForeground.Call(a.hwnd)
	case wmRButtonUp, wmContextMenu:
		menu, _, _ := procCreatePopupMenu.Call()
		a.menuItems, a.menuSubs = nil, nil
		a.appendItem(menu, 0, idPlayPause, i18n.T(a.playTip()))
		a.appendItem(menu, 0, idPrev, i18n.T("Previous"))
		a.appendItem(menu, 0, idNext, i18n.T("Next track"))
		procAppendMenu.Call(menu, mfSeparator, 0, 0)
		a.appendItem(menu, 0, idTrayShow, i18n.T("Show"))
		a.appendItem(menu, 0, idTrayQuit, i18n.T("Quit"))
		var pt point
		procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		procSetForeground.Call(a.hwnd) // the menu closes when it loses focus
		picked, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCommand, uintptr(pt.X), uintptr(pt.Y), 0, a.hwnd, 0)
		procDestroyMenu.Call(menu)
		switch int(picked) {
		case 0:
		case idTrayShow:
			procShowWindow.Call(a.hwnd, 9)
			procSetForeground.Call(a.hwnd)
		case idTrayQuit:
			procPostMessage.Call(a.hwnd, wmClose, 0, 0)
		default:
			a.command(int(picked))
		}
	}
}

// copyUTF16 puts s in a fixed buffer, cut to fit with its terminating NUL.
func copyUTF16(dst []uint16, s string) {
	n := 0
	for _, r := range s {
		if r == 0 {
			break
		}
		if r > 0xFFFF {
			if n+2 >= len(dst) {
				break
			}
			r -= 0x10000
			dst[n], dst[n+1] = uint16(0xD800+(r>>10)), uint16(0xDC00+(r&0x3FF))
			n += 2
			continue
		}
		if n+1 >= len(dst) {
			break
		}
		dst[n] = uint16(r)
		n++
	}
	dst[n] = 0
}
