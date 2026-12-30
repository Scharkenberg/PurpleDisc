//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

type customDraw struct {
	Hdr                 nmhdr
	Stage               uint32
	DC                  uintptr
	Rect                rect
	ItemSpec            uintptr
	ItemState           uint32
	ItemParam           uintptr
	TextColor, TextBack uint32
	SubItem             int32
}

// rowCells are a row's two columns: a section header in capitals; a track marked when it
// plays (▶) or is liked (♥), an album, artist, playlist or podcast when it is a favorite (♥);
// then the artist, album or owner.
func rowCells(r row, playing, liked bool) (string, string) {
	if r.kind == "header" {
		return strings.ToUpper(r.title), ""
	}
	mark := ""
	if playing {
		mark = "▶ "
	}
	if liked {
		mark += "♥ "
	}
	return mark + r.title, r.meta
}

// cellText answers the list's LVN_GETDISPINFO: the text of one cell it is about to draw.
func (a *app) cellText(it *lvItem) {
	if it.Item < 0 || int(it.Item) >= len(a.rows) {
		return
	}
	r := a.rows[it.Item]
	if it.Mask&2 != 0 && it.SubItem == 0 { // LVIF_IMAGE
		it.Image = int32(a.coverIndex(rowArt(r)))
	}
	if it.Mask&1 == 0 || it.TextMax <= 0 {
		return
	}
	liked := r.track.ID != "" && a.favs["track:"+r.track.ID]
	if k := a.favoriteKey(r); k != "" {
		liked = a.favs[k]
	}
	s, meta := rowCells(r, r.track.ID != "" && r.track.ID == a.playingID, liked)
	if it.SubItem == 1 {
		s = meta
	}
	buf := unsafe.Slice(it.Text, it.TextMax)
	// utf16.Encode, not StringToUTF16: a NUL in a reply's title would panic in the
	// window procedure. The cell simply ends there.
	n := copy(buf, utf16.Encode([]rune(s)))
	if n == len(buf) {
		n-- // cut when it does not fit
	}
	buf[n] = 0
}

// showRows shows a new page; the one it replaces is kept for Back.
func (a *app) showRows(rows []row, title string) { a.showPage(rows, title, true) }

// showPage shows rows; push keeps the page it replaces for Back.
func (a *app) showPage(rows []row, title string, push bool) {
	a.endPrompt()
	if push && len(a.rows) > 0 && a.page != "" {
		a.history = append(a.history, page{a.rows, a.page, a.listKey, a.listTitle, a.topRow(), a.selected(), a.lyricsFor, a.lyricTimes})
		if len(a.history) > 20 {
			a.history = a.history[1:]
		}
	}
	a.rows, a.lyricsFor, a.lyricTimes, a.lyricLine = rows, "", nil, -1
	a.listKey, a.listTitle = "", ""
	if title != "" {
		a.page = title
	}
	a.fill(0, -1)
	a.setStatus(fmt.Sprintf("%s · %d", a.page, len(rows)))
}

// noteSelection puts when the selected liked track was liked in the status line, beside the
// page and its count; another row restores the plain line.
func (a *app) noteSelection() {
	if a.listKey != engine.ListLiked {
		return
	}
	s := fmt.Sprintf("%s · %d", a.page, len(a.rows))
	if i := a.selected(); i >= 0 && i < len(a.rows) {
		if on := engine.LikedOn(a.rows[i].track.AddedAt); on != "" {
			s += " · " + on
		}
	}
	a.setStatus(s)
}

func (a *app) back() {
	if len(a.history) == 0 {
		return
	}
	a.endPrompt()
	p := a.history[len(a.history)-1]
	a.history = a.history[:len(a.history)-1]
	a.generation++ // a page still loading must not replace this one
	a.rows, a.page, a.lyricsFor, a.lyricTimes, a.lyricLine = p.rows, p.title, p.lyricsFor, p.lyricTimes, -1
	a.listKey, a.listTitle = p.listKey, p.listTitle
	a.sortKey = engine.ListSort(a.listKey) // the page's own kept sort, not the one left
	a.fill(p.top, p.sel)
	a.setStatus(fmt.Sprintf("%s · %d", a.page, len(a.rows)))
	if a.lyricsFor != "" && a.playingID != "" && a.lyricsFor != a.playingID {
		a.loadLyrics(false) // lyrics of a track that has stopped playing
	}
}

// fill shows a.rows, scrolled to top with sel selected: the list only learns the count.
func (a *app) fill(top, sel int) {
	a.twoColumns = slices.ContainsFunc(a.rows, func(r row) bool { return r.meta != "" })
	a.dropCoverRequests()
	a.showImages()
	procSendMessage.Call(a.list, lvmSetItemCount, uintptr(len(a.rows)), 0)
	a.setColumns()
	a.selectRow(sel)
	a.scrollTo(top)
	procInvalidateRect.Call(a.list, 0, 0)
}

// redrawRows repaints the visible rows, for a changed ▶ or ♥.
func (a *app) redrawRows() { procInvalidateRect.Call(a.list, 0, 0) }

// setColumns splits the list 55/45 when the page has a second column, else gives the
// first all of it (lyrics, moods).
func (a *app) setColumns() {
	var r rect
	procGetClientRect.Call(a.list, uintptr(unsafe.Pointer(&r)))
	first := r.Right
	if a.twoColumns {
		first = r.Right * 55 / 100
	}
	procSendMessage.Call(a.list, lvmSetColumnWidth, 0, uintptr(first))
	procSendMessage.Call(a.list, lvmSetColumnWidth, 1, uintptr(r.Right-first))
}

// selectRow selects and focuses row i, or clears the selection for -1.
func (a *app) selectRow(i int) {
	it := lvItem{StateMask: 3} // LVIS_FOCUSED | LVIS_SELECTED
	procSendMessage.Call(a.list, lvmSetItemState, ^uintptr(0), uintptr(unsafe.Pointer(&it)))
	if i >= 0 && i < len(a.rows) {
		it.State = 3
		procSendMessage.Call(a.list, lvmSetItemState, uintptr(i), uintptr(unsafe.Pointer(&it)))
	}
}

func (a *app) topRow() int {
	n, _, _ := procSendMessage.Call(a.list, lvmGetTopIndex, 0, 0)
	return int(int32(n))
}

// scrollTo scrolls row top to the top of the list.
func (a *app) scrollTo(top int) {
	r := rect{} // Left 0: LVIR_BOUNDS
	if ok, _, _ := procSendMessage.Call(a.list, lvmGetItemRect, 0, uintptr(unsafe.Pointer(&r))); ok != 0 {
		procSendMessage.Call(a.list, lvmScroll, 0, uintptr((top-a.topRow())*int(r.Bottom-r.Top)))
	}
}

// showHint puts the sign-in hint in the empty list.
func (a *app) showHint() {
	a.rows, a.page = []row{{kind: "hint", title: i18n.T("Paste your ARL and sign in.")}}, ""
	a.lyricsFor, a.lyricTimes, a.pendingTrack, a.pendingCollection, a.queue, a.episodeMode = "", nil, nil, nil, nil, false
	a.fill(0, -1)
}

// ---- cover art ----
// Covers are fetched through the engine (offline mode refused, 15 s timeout) at the
// smallest CDN size that covers the drawn size, decoded and scaled here, and kept as
// thumbnails in an image list of thumbSlots (about 5 KB each at 150 %): the list view
// draws them beside the rows, the now-playing static the larger one. Rows ask for a
// cover when they are drawn; the newest request goes first, a new page drops the
// unstarted ones, and a failure leaves the placeholder until the page is shown again.

const thumbSlots = 256

// coverSizes are the square edges the Deezer image CDN serves.
var coverSizes = []int{56, 120, 250, 500, 1000}

var cdnSize = regexp.MustCompile(`/\d+x\d+-`)

// coverURL asks the CDN for the smallest size of at least px; other URLs stay as they are.
func coverURL(url string, px int) string {
	size := coverSizes[len(coverSizes)-1]
	for _, s := range coverSizes {
		if s >= px {
			size = s
			break
		}
	}
	return cdnSize.ReplaceAllLiteralString(url, fmt.Sprintf("/%dx%d-", size, size))
}

// thumbnail crops img to its centered square and averages it down (or samples it up) to
// px x px, as top-down BGRA rows for a DIB; flip mirrors it for a right-to-left window,
// which mirrors it back.
func thumbnail(img image.Image, px int, flip bool) []byte {
	b := img.Bounds()
	side := min(b.Dx(), b.Dy())
	x0, y0 := b.Min.X+(b.Dx()-side)/2, b.Min.Y+(b.Dy()-side)/2
	out := make([]byte, px*px*4)
	for y := range px {
		sy0, sy1 := y0+y*side/px, max(y0+(y+1)*side/px, y0+y*side/px+1)
		for x := range px {
			sx0, sx1 := x0+x*side/px, max(x0+(x+1)*side/px, x0+x*side/px+1)
			var r, g, bl, n uint32
			for sy := sy0; sy < sy1; sy++ {
				for sx := sx0; sx < sx1; sx++ {
					cr, cg, cb, _ := img.At(sx, sy).RGBA()
					r, g, bl, n = r+cr>>8, g+cg>>8, bl+cb>>8, n+1
				}
			}
			dx := x
			if flip {
				dx = px - 1 - x
			}
			o := (y*px + dx) * 4
			out[o], out[o+1], out[o+2], out[o+3] = byte(bl/n), byte(g/n), byte(r/n), 255
		}
	}
	return out
}

// bitmap makes a 32-bit DIB of w x h from BGRA pixels.
func bitmap(pix []byte, w, h int) uintptr {
	type header struct {
		Size                 uint32
		Width, Height        int32
		Planes, BitCount     uint16
		Compression, SizeImg uint32
		XPels, YPels         int32
		Used, Important      uint32
	}
	hd := header{Size: 40, Width: int32(w), Height: -int32(h), Planes: 1, BitCount: 32}
	var bits unsafe.Pointer
	hbm, _, _ := procCreateDIBSection.Call(0, uintptr(unsafe.Pointer(&hd)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbm != 0 {
		copy(unsafe.Slice((*byte)(bits), len(pix)), pix)
	}
	return hbm
}

// padRight widens px x px BGRA pixels by gap transparent columns on the right: the space
// between a row's cover and its title (a right-to-left list mirrors it to the left).
func padRight(pix []byte, px, gap int) []byte {
	out := make([]byte, (px+gap)*px*4)
	for y := range px {
		copy(out[y*(px+gap)*4:], pix[y*px*4:(y+1)*px*4])
	}
	return out
}

type coverRequest struct {
	url string
	px  int
	big bool // the now-playing cover
}

// makeImageLists sizes the thumbnails for the window's DPI: 24 logical pixels beside a
// row, 36 for the now-playing cover. Index 0 of the row list is the placeholder.
func (a *app) makeImageLists() {
	px, big := int(24*a.scale+0.5), int(36*a.scale+0.5)
	if px == a.thumbPx && big == a.bigPx {
		return
	}
	for _, l := range []uintptr{a.thumbs, a.bigThumb} {
		if l != 0 {
			procImageListDestroy.Call(l)
		}
	}
	a.thumbPx, a.bigPx, a.thumbGap = px, big, int(4*a.scale+0.5)
	a.thumbs, _, _ = procImageListCreate.Call(uintptr(px+a.thumbGap), uintptr(px), 0x20, 1+thumbSlots, 0) // ILC_COLOR32, with a clear strip before the title
	a.bigThumb, _, _ = procImageListCreate.Call(uintptr(big), uintptr(big), 0x20, 1, 0)
	a.coverIdx, a.coverSlotURL, a.nextSlot, a.nowReady = map[string]int{}, map[int]string{}, 1, false
	a.placeholder()
	if a.nowArt != "" {
		a.requestCover(coverRequest{a.nowArt, a.bigPx, true})
	}
	a.showImages()
}

// placeholder paints index 0, the square shown until a cover arrives or when there is none.
func (a *app) placeholder() {
	c, _, _ := procGetSysColor.Call(15) // COLOR_BTNFACE
	if a.dark && !a.highContrast {
		c = 0x2d2d2d
	}
	pix := make([]byte, a.thumbPx*a.thumbPx*4)
	for i := 0; i < len(pix); i += 4 {
		pix[i], pix[i+1], pix[i+2], pix[i+3] = byte(c>>16), byte(c>>8), byte(c), 255
	}
	hbm := bitmap(padRight(pix, a.thumbPx, a.thumbGap), a.thumbPx+a.thumbGap, a.thumbPx)
	if n, _, _ := procImageListCount.Call(a.thumbs); n == 0 {
		procImageListAdd.Call(a.thumbs, hbm, 0)
	} else {
		procImageListReplace.Call(a.thumbs, 0, hbm, 0)
	}
	procDeleteObject.Call(hbm)
}

// showImages gives the list its thumbnails when the page has any cover, else none, so
// lyrics and moods keep their whole width.
func (a *app) showImages() {
	images := uintptr(0)
	if slices.ContainsFunc(a.rows, func(r row) bool { return rowArt(r) != "" }) {
		images = a.thumbs
	}
	procSendMessage.Call(a.list, 0x1003, 1, images) // LVM_SETIMAGELIST, LVSIL_SMALL
}

func rowArt(r row) string {
	if r.art != "" {
		return r.art
	}
	return r.track.ArtworkURL
}

// coverIndex is the image for a row's cover: the thumbnail when it is here, else the
// placeholder, asking for the cover once.
func (a *app) coverIndex(url string) int {
	if url == "" {
		return 0
	}
	if i, ok := a.coverIdx[url]; ok {
		return i
	}
	if !a.coverWant[url] && !a.coverFail[url] {
		a.coverWant[url] = true
		a.requestCover(coverRequest{url, a.thumbPx, false})
	}
	return 0
}

func (a *app) requestCover(r coverRequest) {
	a.coverMu.Lock()
	a.coverQueue = append(a.coverQueue, r)
	a.coverMu.Unlock()
	a.coverCond.Signal()
}

// dropCoverRequests forgets the requests no worker has started, for a new page.
func (a *app) dropCoverRequests() {
	a.coverMu.Lock()
	dropped := a.coverQueue
	a.coverQueue = nil
	for _, r := range dropped {
		if r.big { // the now-playing cover is not a page's: it stays asked for
			a.coverQueue = append(a.coverQueue, r)
		} else {
			delete(a.coverWant, r.url)
		}
	}
	a.coverMu.Unlock()
	clear(a.coverFail)
}

// coverWorker fetches and decodes covers, newest request first; each request wakes one
// worker (requestCover).
func (a *app) coverWorker() {
	for {
		a.coverMu.Lock()
		for len(a.coverQueue) == 0 {
			a.coverCond.Wait()
		}
		n := len(a.coverQueue)
		r := a.coverQueue[n-1]
		a.coverQueue = a.coverQueue[:n-1]
		a.coverMu.Unlock()
		var pix []byte
		if b, err := engine.Fetch(coverURL(r.url, r.px)); err == nil {
			if img, _, err := image.Decode(bytes.NewReader(b)); err == nil {
				pix = thumbnail(img, r.px, i18n.RTL())
			}
		}
		a.dispatch(func() { a.coverDone(r, pix) })
	}
}

// coverDone puts a fetched cover in its image list (or notes the failure) and repaints.
func (a *app) coverDone(r coverRequest, pix []byte) {
	if r.big {
		if r.url == a.nowArt && r.px == a.bigPx && pix != nil {
			hbm := bitmap(pix, r.px, r.px)
			if n, _, _ := procImageListCount.Call(a.bigThumb); n == 0 {
				procImageListAdd.Call(a.bigThumb, hbm, 0)
			} else {
				procImageListReplace.Call(a.bigThumb, 0, hbm, 0)
			}
			procDeleteObject.Call(hbm)
			a.nowReady = true
			procInvalidateRect.Call(a.child(idCover), 0, 0)
		}
		return
	}
	delete(a.coverWant, r.url)
	if r.px != a.thumbPx {
		return // the DPI changed meanwhile
	}
	if pix == nil {
		a.coverFail[r.url] = true
		return
	}
	slot := a.nextSlot
	a.nextSlot = slot%thumbSlots + 1
	hbm := bitmap(padRight(pix, r.px, a.thumbGap), r.px+a.thumbGap, r.px)
	if old, used := a.coverSlotURL[slot]; used {
		delete(a.coverIdx, old)
		procImageListReplace.Call(a.thumbs, uintptr(slot), hbm, 0)
	} else {
		procImageListAdd.Call(a.thumbs, hbm, 0)
	}
	procDeleteObject.Call(hbm)
	a.coverSlotURL[slot], a.coverIdx[r.url] = r.url, slot
	a.redrawRows()
}

// setNowCover shows the playing track's cover beside the status lines.
func (a *app) setNowCover(url string) {
	if url == a.nowArt {
		return
	}
	a.nowArt, a.nowReady = url, false
	a.tintStatus(url)
	procInvalidateRect.Call(a.child(idCover), 0, 0)
	if url != "" {
		a.requestCover(coverRequest{url, a.bigPx, true})
	}
}

// drawCover paints the now-playing cover, or a note on the placeholder color.
func (a *app) drawCover(d *drawItem) {
	if a.nowReady {
		procImageListDraw.Call(a.bigThumb, 0, d.DC, uintptr(d.Rect.Left), uintptr(d.Rect.Top), 0)
		return
	}
	c, _, _ := procGetSysColor.Call(15)
	text, _, _ := procGetSysColor.Call(8)
	if a.dark && !a.highContrast {
		c, text = 0x2d2d2d, 0xb0b0b0
	}
	brush, _, _ := procCreateBrush.Call(c)
	procFillRect.Call(d.DC, uintptr(unsafe.Pointer(&d.Rect)), brush)
	procDeleteObject.Call(brush)
	old, _, _ := procSelectObject.Call(d.DC, a.iconFont)
	procSetBkMode.Call(d.DC, 1)
	procSetTextColor.Call(d.DC, text)
	glyph, _ := syscall.UTF16PtrFromString("") // MusicNote
	procDrawText.Call(d.DC, uintptr(unsafe.Pointer(glyph)), 1, uintptr(unsafe.Pointer(&d.Rect)), 0x25)
	procSelectObject.Call(d.DC, old)
}

// customDraw sets section headers in bold on a faint band, with a rule above each one
// after the first, and lyrics lines spelled in Latin letters smaller, in italics.
func (a *app) customDraw(cd *customDraw) uintptr {
	header := func() bool { i := int(cd.ItemSpec); return i < len(a.rows) && a.rows[i].kind == "header" }
	switch cd.Stage {
	case 0x1: // CDDS_PREPAINT
		return 0x20 // CDRF_NOTIFYITEMDRAW
	case 0x10001: // CDDS_ITEMPREPAINT
		if i := int(cd.ItemSpec); i < len(a.rows) && a.rows[i].kind == "lyricLatin" && a.latinFont != 0 {
			procSelectObject.Call(cd.DC, a.latinFont)
			return 0x2 // CDRF_NEWFONT
		}
		if header() {
			procSelectObject.Call(cd.DC, a.boldFont)
			if !a.highContrast {
				band, _, _ := procGetSysColor.Call(15) // COLOR_BTNFACE
				if a.dark {
					band = 0x2b2b2b
				}
				cd.TextBack = uint32(band)
			}
			return 0x2 | 0x10 // CDRF_NEWFONT | CDRF_NOTIFYPOSTPAINT
		}
	case 0x10002: // CDDS_ITEMPOSTPAINT
		if header() && cd.ItemSpec > 0 {
			c, _, _ := procGetSysColor.Call(16) // COLOR_BTNSHADOW
			if a.dark && !a.highContrast {
				c = 0x5a5a5a
			}
			brush, _, _ := procCreateBrush.Call(c)
			line := rect{cd.Rect.Left, cd.Rect.Top, cd.Rect.Right, cd.Rect.Top + int32(max(1, a.scale))}
			procFillRect.Call(cd.DC, uintptr(unsafe.Pointer(&line)), brush)
			procDeleteObject.Call(brush)
		}
	}
	return 0
}
