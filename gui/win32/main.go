//go:build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unicode"
	"unsafe"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/pictures"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"
	version "github.com/Scharkenberg/PurpleDisc/v4/internal/version"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const (
	className         = "PurpleDiscWin32"
	titleText         = "Purple Disc for Deezer"
	wmApp             = 0x8000
	wmUpdates         = wmApp + 1
	wmShutdownDone    = wmApp + 2
	wmCommand         = 0x0111
	wmKeyDown         = 0x0100
	wmContextMenu     = 0x007b
	wmInitMenuPopup   = 0x0117
	wmAppCommand      = 0x0319
	emSetPasswordChar = 0x00cc
	tbThumbTrack      = 5
	tbEndTrack        = 8
	wsClipChildren    = 0x02000000
	wsExLayoutRTL     = 0x00400000
	spiSetNCM         = 0x002a
	vkReturn          = 0x0d
	vkBack            = 0x08
	vkSpace           = 0x20
	vkLeft            = 0x25
	vkRight           = 0x27
	vkControl         = 0x11
	wmSize            = 0x0005
	wmClose           = 0x0010
	wmDestroy         = 0x0002
	wmEraseBkgnd      = 0x0014
	wmCtlColorEdit    = 0x0133
	wmCtlColorList    = 0x0134
	wmCtlColorStatic  = 0x0138
	emSetCueBanner    = 0x1501
	wmSetFont         = 0x0030
	wmTimer           = 0x0113
	wmHScroll         = 0x0114
	wmSettingChange   = 0x001a
	wmThemeChanged    = 0x031a
	wmDPIChanged      = 0x02e0
	wsVisible         = 0x10000000
	wsChild           = 0x40000000
	wsExControlParent = 0x00010000
	wsBorder          = 0x00800000
	wsTabStop         = 0x00010000
	wsOverlapped      = 0x00CF0000
	bsPushButton      = 0
	esAutoHScroll     = 0x0080
	esPassword        = 0x0020
	ssEndEllipsis     = 0x0000000C | 0x4000 // SS_LEFTNOWORDWRAP, SS_ENDELLIPSIS: one line, cut with "…"
	ssNotify          = 0x0100              // SS_NOTIFY: a click comes as WM_COMMAND (STN_CLICKED, 0)
	// The list is a virtual list view (LVS_OWNERDATA): it asks for the text of the rows
	// it draws, so a page of any length is one LVM_SETITEMCOUNT.
	lvsList            = 0x1 | 0x4 | 0x8 | 0x40 | 0x1000 | 0x4000 // REPORT, SINGLESEL, SHOWSELALWAYS, SHAREIMAGELISTS, OWNERDATA, NOCOLUMNHEADER
	lvmSetBkColor      = 0x1001
	lvmGetNextItem     = 0x100c
	lvmGetItemRect     = 0x100e
	lvmHitTest         = 0x1012
	lvmEnsureVisible   = 0x1013
	lvmScroll          = 0x1014
	lvmSetColumnWidth  = 0x101e
	lvmSetTextColor    = 0x1024
	lvmSetTextBkColor  = 0x1026
	lvmGetTopIndex     = 0x1027
	lvmGetCountPerPage = 0x1028
	lvmSetItemState    = 0x102b
	lvmSetItemCount    = 0x102f
	lvmSetExStyle      = 0x1036
	lvmInsertColumn    = 0x1061
	lvnGetDispInfo     = -177
	nmDblClk           = -3
	ttnGetDispInfo     = -530
	wmNotify           = 0x004e
	wmDrawItem         = 0x002b
	tbmGetPos          = 0x0400
	tbmSetPos          = 0x0405
	tbmSetRange        = 0x0406
	tbsNoTicks         = 0x0010
	spiGetNCM          = 0x0029
	swpNoZOrder        = 0x0004
	swpNoActivate      = 0x0010
	minWindowWidth     = 480
	mfGrayed           = 0x0001
	mfChecked          = 0x0008
	mfPopup            = 0x0010
	mfSeparator        = 0x0800
	mfByPosition       = 0x0400
	tpmReturnCommand   = 0x0100
	idSearch           = 100
	idSearchGo         = 101
	idHome             = 102
	idLiked            = 103
	idPlaylists        = 104
	idFlow             = 105
	idCharts           = 106
	idPodcasts         = 107
	idRecent           = 108
	idNewPlaylist      = 109
	idLibrary          = 110
	idQueue            = 111
	idLike             = 112
	idPrev             = 113
	idPlayPause        = 114
	idStop             = 115
	idNext             = 116
	idRadio            = 117
	idLyrics           = 119
	idDownload         = 122
	idPin              = 123
	idConnect          = 124
	idRemote           = 125
	idList             = 126
	idStatus           = 127
	idTrack            = 128
	idSignOut          = 130
	idAddQueue         = 131
	idOfflineMode      = 132
	idSeek             = 135
	idVolume           = 136
	idVolumeIcon       = 137
	idCover            = 138
	// Menu-only commands; 1 and 2 are IDOK and IDCANCEL, sent by Enter and Escape.
	idUpdate         = 201
	idGapless        = 202
	idReplayGain     = 203
	idRemoteInfo     = 204 // the web remote's address and code, again
	idAutoplay       = 205
	idQuality        = 210 // + 0..2
	idShuffle        = 220
	idRepeat         = 230 // + 0..2
	idCrossfade      = 240 // + index in fades
	idSpeed          = 250 // + index in speeds
	idMono           = 260
	idEqualizer      = 261
	idPreset         = 270 // + index in audio.EQPresetNames
	idSleep          = 290 // + index in presets
	idBack           = 300
	idFind           = 301
	idPlay           = 302
	idPlayNext       = 303
	idOpen           = 304
	idCancelDownload = 305
	idFavorite       = 306
	idLikeNow        = 307
	idCopyLink       = 308
	idStationFav     = 309
	idAfterSearch    = 310 // + the index in afterModes
	idGoAlbum        = 320
	idGoArtist       = 321
)

var (
	user32               = syscall.NewLazyDLL("user32.dll")
	kernel32             = syscall.NewLazyDLL("kernel32.dll")
	comctl32             = syscall.NewLazyDLL("comctl32.dll")
	procLoadIconScaled   = comctl32.NewProc("LoadIconWithScaleDown")
	procMetricsForDpi    = user32.NewProc("GetSystemMetricsForDpi")
	procDestroyIcon      = user32.NewProc("DestroyIcon")
	gdi32                = syscall.NewLazyDLL("gdi32.dll")
	dwmapi               = syscall.NewLazyDLL("dwmapi.dll")
	procRegisterClass    = user32.NewProc("RegisterClassExW")
	procCreateWindow     = user32.NewProc("CreateWindowExW")
	procDefWindowProc    = user32.NewProc("DefWindowProcW")
	procShowWindow       = user32.NewProc("ShowWindow")
	procUpdateWindow     = user32.NewProc("UpdateWindow")
	procGetMessage       = user32.NewProc("GetMessageW")
	procIsDialogMessage  = user32.NewProc("IsDialogMessageW")
	procTranslate        = user32.NewProc("TranslateMessage")
	procTranslateAccel   = user32.NewProc("TranslateAcceleratorW")
	procGetKeyState      = user32.NewProc("GetKeyState")
	procCreateAccel      = user32.NewProc("CreateAcceleratorTableW")
	procDispatch         = user32.NewProc("DispatchMessageW")
	procPostMessage      = user32.NewProc("PostMessageW")
	procSendMessage      = user32.NewProc("SendMessageW")
	procSetWindowText    = user32.NewProc("SetWindowTextW")
	procGetWindowRect    = user32.NewProc("GetWindowRect")
	procGetWindowText    = user32.NewProc("GetWindowTextW")
	procGetTextLength    = user32.NewProc("GetWindowTextLengthW")
	procDestroyWindow    = user32.NewProc("DestroyWindow")
	procMessageBox       = user32.NewProc("MessageBoxW")
	procSetTimer         = user32.NewProc("SetTimer")
	procKillTimer        = user32.NewProc("KillTimer")
	procGetModule        = kernel32.NewProc("GetModuleHandleW")
	procLoadLibrary      = kernel32.NewProc("LoadLibraryW")
	procGetProcAddress   = kernel32.NewProc("GetProcAddress")
	procFindResource     = kernel32.NewProc("FindResourceW")
	procSizeofResource   = kernel32.NewProc("SizeofResource")
	procLoadResource     = kernel32.NewProc("LoadResource")
	procLockResource     = kernel32.NewProc("LockResource")
	procInitCommon       = comctl32.NewProc("InitCommonControls")
	procCreateFont       = gdi32.NewProc("CreateFontIndirectW")
	procDeleteObject     = gdi32.NewProc("DeleteObject")
	procCreateDIBSection = gdi32.NewProc("CreateDIBSection")
	procImageListCreate  = comctl32.NewProc("ImageList_Create")
	procImageListDestroy = comctl32.NewProc("ImageList_Destroy")
	procImageListAdd     = comctl32.NewProc("ImageList_Add")
	procImageListReplace = comctl32.NewProc("ImageList_Replace")
	procImageListDraw    = comctl32.NewProc("ImageList_Draw")
	procImageListCount   = comctl32.NewProc("ImageList_GetImageCount")
	procSelectObject     = gdi32.NewProc("SelectObject")
	procGetTextMetrics   = gdi32.NewProc("GetTextMetricsW")
	procAddFontMem       = gdi32.NewProc("AddFontMemResourceEx")
	procGetDC            = user32.NewProc("GetDC")
	procReleaseDC        = user32.NewProc("ReleaseDC")
	procSetWindowPos     = user32.NewProc("SetWindowPos")
	procGetPlacement     = user32.NewProc("GetWindowPlacement")
	procSetPlacement     = user32.NewProc("SetWindowPlacement")
	procBeginDefer       = user32.NewProc("BeginDeferWindowPos")
	procDeferWindowPos   = user32.NewProc("DeferWindowPos")
	procEndDefer         = user32.NewProc("EndDeferWindowPos")
	procGetClientRect    = user32.NewProc("GetClientRect")
	procClientToScreen   = user32.NewProc("ClientToScreen")
	procScreenToClient   = user32.NewProc("ScreenToClient")
	procFillRect         = user32.NewProc("FillRect")
	procCreatePen        = gdi32.NewProc("CreatePen")
	procGetStockObject   = gdi32.NewProc("GetStockObject")
	procRoundRect        = gdi32.NewProc("RoundRect")
	procExcludeClipRect  = gdi32.NewProc("ExcludeClipRect")
	procInvalidateRect   = user32.NewProc("InvalidateRect")
	procGetSysColorBrush = user32.NewProc("GetSysColorBrush")
	procGetSysColor      = user32.NewProc("GetSysColor")
	procGetDpiForWindow  = user32.NewProc("GetDpiForWindow")
	procGetDlgItem       = user32.NewProc("GetDlgItem")
	procSetFocus         = user32.NewProc("SetFocus")
	procGetFocus         = user32.NewProc("GetFocus")
	procEnableWindow     = user32.NewProc("EnableWindow")
	procPostQuitMessage  = user32.NewProc("PostQuitMessage")
	procNotifyWinEvent   = user32.NewProc("NotifyWinEvent")
	procCoInitializeEx   = syscall.NewLazyDLL("ole32.dll").NewProc("CoInitializeEx")
	procCoCreateInstance = syscall.NewLazyDLL("ole32.dll").NewProc("CoCreateInstance")
	procLoadImage        = user32.NewProc("LoadImageW")
	procFindWindow       = user32.NewProc("FindWindowW")
	procIsIconic         = user32.NewProc("IsIconic")
	procSetForeground    = user32.NewProc("SetForegroundWindow")
	procSystemInfoDpi    = user32.NewProc("SystemParametersInfoForDpi")
	procSystemInfo       = user32.NewProc("SystemParametersInfoW")
	procSetTextColor     = gdi32.NewProc("SetTextColor")
	procSetBkColor       = gdi32.NewProc("SetBkColor")
	procSetBkMode        = gdi32.NewProc("SetBkMode")
	procCreateBrush      = gdi32.NewProc("CreateSolidBrush")
	procCreatePattern    = gdi32.NewProc("CreatePatternBrush")
	procSetBrushOrg      = gdi32.NewProc("SetBrushOrgEx")
	procDwmSetWindow     = dwmapi.NewProc("DwmSetWindowAttribute")
	procSetWindowTheme   = syscall.NewLazyDLL("uxtheme.dll").NewProc("SetWindowTheme")
	procSetSubclass      = comctl32.NewProc("SetWindowSubclass")
	procDefSubclass      = comctl32.NewProc("DefSubclassProc")
	procShellExecute     = syscall.NewLazyDLL("shell32.dll").NewProc("ShellExecuteW")
	procCreateMenu       = user32.NewProc("CreateMenu")
	procCreatePopupMenu  = user32.NewProc("CreatePopupMenu")
	procAppendMenu       = user32.NewProc("AppendMenuW")
	procDeleteMenu       = user32.NewProc("DeleteMenu")
	procGetMenuCount     = user32.NewProc("GetMenuItemCount")
	procSetMenu          = user32.NewProc("SetMenu")
	procTrackPopupMenu   = user32.NewProc("TrackPopupMenu")
	procDestroyMenu      = user32.NewProc("DestroyMenu")
	procModifyMenu       = user32.NewProc("ModifyMenuW")
	procSetMenuItemInfo  = user32.NewProc("SetMenuItemInfoW")
	procSetMenuInfo      = user32.NewProc("SetMenuInfo")
	procDrawMenuBar      = user32.NewProc("DrawMenuBar")
	procDrawText         = user32.NewProc("DrawTextW")
	procGetWindowDC      = user32.NewProc("GetWindowDC")
	procMapWindowPoints  = user32.NewProc("MapWindowPoints")
	uxthemeModule        uintptr
	setPreferredAppMode  uintptr
	flushMenuThemes      uintptr
)

type point struct{ X, Y int32 }
type msg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}
type wndClassEx struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSmall  uintptr
}
type rect struct{ Left, Top, Right, Bottom int32 }
type minMaxInfo struct{ Reserved, MaxSize, MaxPosition, MinTrackSize, MaxTrackSize point }
type placement struct {
	Length, Flags, ShowCmd uint32
	Min, Max               point
	Normal                 rect
}
type measureItem struct {
	CtlType, CtlID, ItemID, ItemWidth, ItemHeight uint32
	ItemData                                      uintptr
}
type drawItem struct {
	CtlType, CtlID, ItemID, ItemAction, ItemState uint32
	Item, DC                                      uintptr
	Rect                                          rect
	ItemData                                      uintptr
}
type menuInfo struct {
	Size, Mask, Style, YMax uint32
	Back                    uintptr
	ContextHelpID           uint32
	MenuData                uintptr
}
type nmhdr struct {
	From, ID uintptr
	Code     int32
}
type lvItem struct {
	Mask             uint32
	Item, SubItem    int32
	State, StateMask uint32
	Text             *uint16
	TextMax, Image   int32
	Param            uintptr
	Indent, GroupID  int32
	Columns          uint32
	PColumns, PFmt   uintptr
	Group            int32
}
type lvDispInfo struct {
	Hdr  nmhdr
	Item lvItem
}
type lvColumn struct {
	Mask                      uint32
	Fmt, Cx                   int32
	Text                      uintptr
	TextMax, SubItem          int32
	Image, Order              int32
	CxMin, CxDefault, CxIdeal int32
}
type lvHitTest struct {
	Pt                   point
	Flags                uint32
	Item, SubItem, Group int32
}
type toolInfo struct {
	Size, Flags uint32
	Hwnd, ID    uintptr
	Rect        rect
	Inst, Text  uintptr
	Param, Res  uintptr
}
type tipDispInfo struct {
	Hdr   nmhdr
	Text  *uint16
	Buf   [80]uint16
	Inst  uintptr
	Flags uint32
	Param uintptr
}
type menuItemInfo struct {
	Size, Mask, Type, State, ID uint32
	SubMenu, Checked, Unchecked uintptr
	ItemData, TypeData          uintptr
	Chars                       uint32
	Item                        uintptr
}
type accel struct {
	Virt uint8
	_    uint8
	Key  uint16
	Cmd  uint16
}
type logFont struct {
	Height, Width, Escapement, Orientation, Weight int32
	Italic, Underline, StrikeOut, CharSet          uint8
	OutPrecision, ClipPrecision, Quality           uint8
	PitchAndFamily                                 uint8
	FaceName                                       [32]uint16
}
type nonClientMetrics struct {
	Size                                                 uint32
	BorderWidth, ScrollWidth, ScrollHeight, CaptionWidth int32
	CaptionHeight                                        int32
	CaptionFont                                          logFont
	SmallCaptionWidth, SmallCaptionHeight                int32
	SmallCaptionFont                                     logFont
	MenuWidth, MenuHeight                                int32
	MenuFont, StatusFont, MessageFont                    logFont
	PaddedBorderWidth                                    int32
}
type highContrast struct {
	Size, Flags uint32
	Scheme      uintptr
}

type row struct {
	kind  string
	track deezer.Track
	id    string
	title string
	meta  string
	art   string // the cover of an album, playlist, artist or podcast; a track's is its own
	// station is a station row's station (kind "station").
	station deezer.Station
}

// page is a list shown before, kept for Back.
type page struct {
	rows       []row
	title      string
	listKey    string
	listTitle  string
	top, sel   int
	lyricsFor  string
	lyricTimes []deezer.LyricLine
}

// box is a control's place in logical (96 DPI) pixels.
type box struct{ x, y, w, h int }

// saved is what the window remembers between runs (win32.json in the config folder).
type saved struct {
	X, Y, W, H int32
	Maximized  bool
	Page       int
}

// buttons are the push buttons in creation (tab) order with their label keys; a
// button whose text changes lists every text it shows.
var buttons = []struct {
	id   int
	keys []string
}{
	{idHome, []string{"Home"}}, {idLiked, []string{"Liked"}}, {idPlaylists, []string{"Playlists"}},
	{idFlow, []string{"Flow"}}, {idCharts, []string{"Charts"}}, {idPodcasts, []string{"Podcasts"}}, {idRadio, []string{"Live radio"}},
	{idRecent, []string{"Recent"}}, {idSearchGo, []string{"Search"}},
	{idPrev, []string{"Previous"}}, {idPlayPause, []string{"Play", "Pause"}}, {idNext, []string{"Next track"}},
	{idQueue, []string{"Queue"}}, {idLyrics, []string{"Lyrics"}},
}

// menuKeys are the menu bar's titles; their mnemonics come first.
var menuKeys = []string{"Playback", "Go", "App"}

var (
	// New playlist is not a button: it is the Playlists page's first row and a Go menu item.
	navIDs    = []int{idHome, idLiked, idPlaylists, idFlow, idCharts, idPodcasts, idRadio, idRecent}
	bottomIDs = []int{idPrev, idPlayPause, idNext, idQueue, idLyrics}
	presets   = toInts(engine.Choices("sleep")) // minutes; 0 off, -1 end of track
	fades     = toInts(engine.Choices("crossfade"))
	speeds    = engine.Choices("speed")
	// The After a track from search menu's items, in order.
	afterModes = []string{engine.AfterSearchResults, engine.AfterSearchNone, engine.AfterSearchRadio}
)

type app struct {
	// The volume slider's value on its way to the engine (sendVolume): the latest only.
	volMu                                              sync.Mutex
	volNext                                            float64
	volHas, volBusy                                    bool
	hwnd, edit, list, status, trackLabel, seek, volume uintptr
	font                                               uintptr
	backgroundBrush                                    uintptr
	menuBar, menuPlayback, menuGo, menuApp             uintptr
	accels                                             uintptr
	scale                                              float64
	textH                                              int         // the UI font's line height in physical pixels
	need                                               map[int]int // each push button's width for its text (buttonNeeds)
	editProc                                           uintptr
	tip, iconFont, boldFont, latinFont                 uintptr // latinFont: lyrics lines in Latin letters, smaller
	thumbs, bigThumb                                   uintptr // image lists: row thumbnails (0 the placeholder) and the now-playing cover
	thumbPx, bigPx, nextSlot, thumbGap                 int
	coverIdx                                           map[string]int // cover URL -> thumbnail
	coverSlotURL                                       map[int]string
	coverWant, coverFail                               map[string]bool
	coverMu                                            sync.Mutex
	coverQueue                                         []coverRequest
	coverCond                                          *sync.Cond // on coverMu: a request for an idle worker
	nowArt                                             string
	nowReady                                           bool
	menuItems                                          []string // the open menu's items, by item data - menuItemBase
	menuSubs                                           []bool   // which of them open a submenu
	menuBack                                           uintptr
	twoColumns                                         bool // a row on the page has a second column
	dark, highContrast, inter                          bool
	current, playingID                                 string
	np                                                 npCache // refreshPlayer's now-playing
	nowTrack                                           deezer.Track
	rows                                               []row
	history                                            []page
	favs                                               map[string]bool // the engine's favorites set: "track:<id>", "album:<id>", ..., "own:<id>"
	favsVersion                                        uint64
	queue                                              []deezer.Track // episodes only; tracks play from the engine queue
	queueIndex                                         int
	episodeMode                                        bool
	finishedSeen                                       int
	pendingTrack                                       *deezer.Track
	pendingCollection                                  *row // an album or playlist on its way to a playlist
	page                                               string
	listKey, listTitle, sortKey                        string                     // the track list shown, as the engine keeps it (filterList)
	fieldInput                                         func(string)               // the field asks for something else than a search (prompt); nil for a search
	pinsHome                                           []deezer.SearchHistoryItem // what the account pinned to Home
	heard                                              map[string]bool            // episodes heard, as the podcast page last read them
	libRows                                            []row                      // a favorites list's rows as read, for its filter
	searchRows                                         []row                      // the last search's rows, for Show only
	searchKind                                         int                        // an index in moreKinds
	lastQuery                                          string                     // the last search
	unseen                                             int                        // new notifications (the bell)
	lastNav                                            int
	updates                                            chan func()
	closed                                             atomic.Bool
	destroyed                                          bool
	labels                                             map[int][]string
	menuTitles                                         []string
	playbackTitle, playbackTrackID                     string
	playbackState                                      audio.State
	playbackStatusActive                               bool
	generation                                         int
	lyricsFor                                          string             // the track whose lyrics the list shows, "" on other pages
	lyricTimes                                         []deezer.LyricLine // the synced lines, nil for plain lyrics
	deck                                               *deck              // My Deezer Year's deck while it shows
	lyricLine                                          int                // the line selected as sung, -1 for none
	pauseShown                                         bool               // the Play button reads Pause
	seeking                                            bool
	seekable                                           bool // the playing item takes a seek: the bar is enabled
	trackText                                          string
	tick                                               int // timer period in ms, 0 when stopped
	minimized                                          bool
	idleTicks                                          int
	waitingChange                                      bool  // a wait for the engine's change runs (waitForChange)
	changeGen                                          int64 // the change generation that wait returned last
	release                                            update.Info
	taskbar                                            uintptr // ITaskbarList3, 0 until the taskbar button exists
	thumbIcons                                         map[string]uintptr
	windowIcons                                        [2]uintptr              // ICON_SMALL and ICON_BIG at the window's DPI
	thumbPlaying                                       bool                    // the thumbnail button shows Pause
	statusBrush                                        uintptr                 // the status band's glass, tinted with the playing cover's color
	statusTint                                         *pictures.RGB           // the cover's color it was tinted with, nil for none
	aiFilter, aiFilterKnown, aiFilterRead              bool                    // Deezer's AI-music filter, once read (discover.go)
	profiles                                           []deezer.Profile        // the Family plan's members for "Who's listening?"; nil without one
	groups                                             map[string]deezer.Group // the Music Together groups listed, by id
	tuning                                             string                  // the Flow whose genres are listed
	band                                               rect                    // the status lines' band in client pixels
}

func main() {
	mutex, _ := syscall.UTF16PtrFromString("PurpleDisc.Win32")
	if _, err := windows.CreateMutex(nil, false, mutex); err == windows.ERROR_ALREADY_EXISTS {
		name, _ := syscall.UTF16PtrFromString(className)
		if h, _, _ := procFindWindow.Call(uintptr(unsafe.Pointer(name)), 0); h != 0 {
			if iconic, _, _ := procIsIconic.Call(h); iconic != 0 {
				procShowWindow.Call(h, 9) // SW_RESTORE
			}
			procSetForeground.Call(h)
		}
		return
	}
	if dir, err := config.Dir(); err == nil {
		_ = pdlog.OpenFile(dir)
	}
	pdlog.Info("Purple Disc Win32 %s starting", version.Number)
	if lang := config.LoadLanguage(); lang != "" {
		i18n.SetLocale(lang)
	} else {
		i18n.SetLocale(i18n.DetectLocale())
	}
	app := &app{coverWant: map[string]bool{}, coverFail: map[string]bool{}, updates: make(chan func(), 32), queueIndex: -1, scale: 1, lastNav: idHome, favs: map[string]bool{}, seekable: true}
	app.coverCond = sync.NewCond(&app.coverMu)
	app.run()
}

func (a *app) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	procCoInitializeEx.Call(0, 2) // COINIT_APARTMENTTHREADED, for liveStatus
	a.applyTheme()
	a.inter = loadInter()
	engine.SetHostAdvances(false)
	procInitCommon.Call()
	name, _ := syscall.UTF16PtrFromString(className)
	title, _ := syscall.UTF16PtrFromString(titleText)
	inst, _, _ := procGetModule.Call(0)
	icon, _, _ := procLoadImage.Call(inst, 1, 1, 0, 0, 0x8040) // resource 1, IMAGE_ICON, LR_DEFAULTSIZE | LR_SHARED
	wc := wndClassEx{Size: uint32(unsafe.Sizeof(wndClassEx{})), WndProc: windows.NewCallback(func(hwnd, message, wp, lp uintptr) uintptr { return a.wndProc(hwnd, uint32(message), wp, lp) }), Instance: inst, Icon: icon, ClassName: name}
	if atom, _, err := procRegisterClass.Call(uintptr(unsafe.Pointer(&wc))); atom == 0 {
		startFailed("RegisterClassExW", err)
		return
	}
	exStyle := uintptr(wsExControlParent)
	if i18n.RTL() {
		exStyle |= wsExLayoutRTL
	}
	const cwUseDefault = 0x80000000
	var err error
	a.hwnd, _, err = procCreateWindow.Call(exStyle, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(title)), wsOverlapped|wsClipChildren,
		cwUseDefault, cwUseDefault, 920, 660, 0, 0, inst, 0)
	if a.hwnd == 0 {
		startFailed("CreateWindowExW", err)
		return
	}
	if !a.restorePlacement() {
		procShowWindow.Call(a.hwnd, 5)
	}
	procUpdateWindow.Call(a.hwnd)
	for range 8 { // one HTTP/2 connection carries them all
		go a.coverWorker()
	}
	keys := []accel{
		{Virt: 0x09, Key: 'F', Cmd: idFilterList}, // Ctrl+F: the list's filter, else search
		{Virt: 0x09, Key: vkLeft, Cmd: idPrev},    // Ctrl+Left
		{Virt: 0x09, Key: vkRight, Cmd: idNext},   // Ctrl+Right
		{Virt: 0x11, Key: vkLeft, Cmd: idBack},    // Alt+Left
		{Virt: 0x09, Key: 'L', Cmd: idLikeNow},    // Ctrl+L
		{Virt: 0x0D, Key: 'L', Cmd: idLyrics},     // Ctrl+Shift+L
		{Virt: 0x0D, Key: 'P', Cmd: idPrivate},    // Ctrl+Shift+P
	}
	a.accels, _, _ = procCreateAccel.Call(uintptr(unsafe.Pointer(&keys[0])), uintptr(len(keys)))
	go func() {
		if info, err := update.Check(version.Number); err == nil && info.HasUpdate {
			a.dispatch(func() {
				a.release = info
				a.setStatus(i18n.Tf("Update available: v%s", info.Latest))
			})
		}
	}()
	var m msg
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
		if m.Message == wmKeyDown && !a.closed.Load() && a.key(m.Hwnd, m.WParam, m.LParam) {
			continue
		}
		// Ctrl+Left and Ctrl+Right stay word moves in the field; the other shortcuts work there.
		if m.Hwnd != a.edit || !((m.WParam == vkLeft || m.WParam == vkRight) && keyDown(vkControl)) {
			if done, _, _ := procTranslateAccel.Call(a.hwnd, a.accels, uintptr(unsafe.Pointer(&m))); done != 0 {
				continue
			}
		}
		if handled, _, _ := procIsDialogMessage.Call(a.hwnd, uintptr(unsafe.Pointer(&m))); handled != 0 {
			continue
		}
		procTranslate.Call(uintptr(unsafe.Pointer(&m)))
		procDispatch.Call(uintptr(unsafe.Pointer(&m)))
	}
}

// key handles Enter in the field and Enter, Space and Backspace on the list.
func (a *app) key(hwnd, vk, lp uintptr) bool {
	if hwnd != a.edit && hwnd != a.list || lp&(1<<30) != 0 && vk != vkBack {
		return (hwnd == a.edit || hwnd == a.list) && vk == vkReturn // a held Enter repeats nothing
	}
	switch {
	case hwnd == a.list && a.deckKey(vk): // My Deezer Year's deck takes its keys while it shows
	case hwnd == a.edit && vk == vkReturn:
		a.search()
	case hwnd == a.list && vk == vkReturn:
		a.activateSelected()
	case hwnd == a.list && vk == vkSpace:
		a.command(idPlayPause)
	case hwnd == a.list && vk == vkBack:
		a.back()
	default:
		return false
	}
	return true
}

func startFailed(call string, err error) {
	pdlog.Warn("%s: %v", call, err)
	text, _ := syscall.UTF16PtrFromString(i18n.T("Purple Disc couldn't start.") + "\n\n" + call + ": " + err.Error())
	title, _ := syscall.UTF16PtrFromString(titleText)
	procMessageBox.Call(0, uintptr(unsafe.Pointer(text)), uintptr(unsafe.Pointer(title)), 0x10) // MB_ICONERROR
}

// loadInter makes Inter (resource 2, RCDATA) available to this process only.
func loadInter() bool {
	res, _, _ := procFindResource.Call(0, 2, 10)
	if res == 0 {
		return false
	}
	size, _, _ := procSizeofResource.Call(0, res)
	data, _, _ := procLoadResource.Call(0, res)
	p, _, _ := procLockResource.Call(data)
	var fonts uint32
	h, _, _ := procAddFontMem.Call(p, size, 0, uintptr(unsafe.Pointer(&fonts)))
	return h != 0
}

func savedPath() string { return filepath.Join(configDir(), "win32.json") }

// restorePlacement shows the window where it was last closed; false on a first run.
func (a *app) restorePlacement() bool {
	b, err := os.ReadFile(savedPath())
	var s saved
	if err != nil || json.Unmarshal(b, &s) != nil || s.W <= 0 || s.H <= 0 {
		return false
	}
	if s.Page >= idHome && s.Page <= idRecent {
		a.lastNav = s.Page
	}
	p := placement{Length: uint32(unsafe.Sizeof(placement{})), ShowCmd: 1, Normal: rect{s.X, s.Y, s.X + s.W, s.Y + s.H}}
	if s.Maximized {
		p.ShowCmd = 3
	}
	ok, _, _ := procSetPlacement.Call(a.hwnd, uintptr(unsafe.Pointer(&p)))
	return ok != 0
}

func (a *app) savePlacement() {
	p := placement{Length: uint32(unsafe.Sizeof(placement{}))}
	if ok, _, _ := procGetPlacement.Call(a.hwnd, uintptr(unsafe.Pointer(&p))); ok == 0 {
		return
	}
	n := p.Normal
	b, _ := json.Marshal(saved{X: n.Left, Y: n.Top, W: n.Right - n.Left, H: n.Bottom - n.Top, Maximized: p.ShowCmd == 3 || p.ShowCmd == 2 && p.Flags&2 != 0, Page: a.lastNav})
	_ = config.WriteFile("win32.json", string(b))
}

func (a *app) applyTheme() {
	mode := uintptr(3) // ForceLight
	hc := highContrast{Size: uint32(unsafe.Sizeof(highContrast{}))}
	highContrastOn := false
	if ok, _, _ := procSystemInfo.Call(0x0042, uintptr(hc.Size), uintptr(unsafe.Pointer(&hc)), 0); ok != 0 {
		highContrastOn = hc.Flags&1 != 0
	}
	if highContrastOn {
		mode = 0 // Default
	} else {
		theme := ""
		if dir, err := config.Dir(); err == nil {
			if b, err := os.ReadFile(filepath.Join(dir, "settings.json")); err == nil {
				var settings struct {
					Theme string `json:"theme"`
				}
				_ = json.Unmarshal(b, &settings)
				theme = strings.ToLower(strings.TrimSpace(settings.Theme))
			}
		}
		switch theme {
		case "dark":
			mode = 2 // ForceDark
		case "light":
			mode = 3 // ForceLight
		default:
			key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`, registry.QUERY_VALUE)
			if err == nil {
				light, _, err := key.GetIntegerValue("AppsUseLightTheme")
				key.Close()
				if err == nil && light == 0 {
					mode = 2
				}
			}
		}
	}
	oldDark := a.dark
	a.highContrast = highContrastOn
	a.dark = mode == 2
	if oldDark && a.backgroundBrush != 0 {
		procDeleteObject.Call(a.backgroundBrush)
	}
	if a.dark {
		brush, _, _ := procCreateBrush.Call(0x202020)
		if brush != 0 {
			a.backgroundBrush = brush
		}
	} else {
		a.backgroundBrush, _, _ = procGetSysColorBrush.Call(5) // COLOR_WINDOW
	}
	if uxthemeModule == 0 {
		dll, _ := syscall.UTF16PtrFromString("uxtheme.dll")
		uxthemeModule, _, _ = procLoadLibrary.Call(uintptr(unsafe.Pointer(dll)))
		if uxthemeModule != 0 {
			setPreferredAppMode, _, _ = procGetProcAddress.Call(uxthemeModule, 135)
			flushMenuThemes, _, _ = procGetProcAddress.Call(uxthemeModule, 136)
		}
	}
	if setPreferredAppMode != 0 {
		_, _, _ = syscall.SyscallN(setPreferredAppMode, mode)
	}
	if flushMenuThemes != 0 {
		_, _, _ = syscall.SyscallN(flushMenuThemes)
	}
	if a.hwnd != 0 && !a.highContrast {
		dark := uint32(0)
		if a.dark {
			dark = 1
		}
		result, _, _ := procDwmSetWindow.Call(a.hwnd, 20, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
		if result != 0 {
			procDwmSetWindow.Call(a.hwnd, 19, uintptr(unsafe.Pointer(&dark)), unsafe.Sizeof(dark))
		}
	}
}

func (a *app) wndProc(hwnd uintptr, message uint32, wp, lp uintptr) uintptr {
	if message == wmTaskbarCreated && message != 0 {
		a.taskbarCreated()
		a.addTray() // Explorer restarted: the icon again
		return 0
	}
	switch message {
	case wmTray:
		a.trayMessage(lp)
		return 0
	case 0x0001: // WM_CREATE
		a.hwnd = hwnd
		if dpi, _, _ := procGetDpiForWindow.Call(hwnd); dpi != 0 {
			a.scale = float64(dpi) / 96
		}
		procSetWindowPos.Call(hwnd, 0, 0, 0, uintptr(920*a.scale), uintptr(660*a.scale), 0x0001|swpNoZOrder|swpNoActivate) // SWP_NOMOVE
		a.setIcons()
		a.addTray()
		a.applyTheme()
		arl := loadARL()
		a.createControls(arl)
		if arl != "" {
			a.login(arl)
		} else {
			a.showHint()
		}
		return 0
	case wmSize:
		if wp == 1 { // SIZE_MINIMIZED
			a.minimized = true
			a.setTick(a.tick)
			// Out of sight the engine renders the audio ahead and runs on one thread.
			engine.SetBackground(true)
			return 0
		}
		a.layout(int(float64(uint32(lp)&0xffff)/a.scale), int(float64((uint32(lp)>>16)&0xffff)/a.scale))
		if a.minimized {
			a.minimized = false
			a.setTick(500)
			engine.SetBackground(false)
		}
		return 0
	case wmSettingChange, wmThemeChanged:
		theme := message == wmThemeChanged || lp != 0 && windows.UTF16PtrToString(*(**uint16)(unsafe.Pointer(&lp))) == "ImmersiveColorSet"
		font := message == wmSettingChange && wp == spiSetNCM
		if !theme && !font {
			break
		}
		if theme {
			a.applyTheme()
			a.applyControlTheme()
		}
		if font {
			a.applySystemFont()
		}
		procInvalidateRect.Call(hwnd, 0, 1)
		for id := idSearch; id <= idVolumeIcon; id++ {
			if h := a.child(id); h != 0 {
				procInvalidateRect.Call(h, 0, 1)
			}
		}
	case wmDPIChanged:
		dpi := uint32(wp & 0xffff)
		if dpi != 0 {
			a.scale = float64(dpi) / 96
		}
		a.applySystemFont()
		a.setIcons()
		bounds := *(**rect)(unsafe.Pointer(&lp))
		procSetWindowPos.Call(hwnd, 0, uintptr(bounds.Left), uintptr(bounds.Top),
			uintptr(bounds.Right-bounds.Left), uintptr(bounds.Bottom-bounds.Top), swpNoZOrder|swpNoActivate)
		return 0
	case wmEraseBkgnd:
		bounds := rect{}
		procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&bounds)))
		procFillRect.Call(wp, uintptr(unsafe.Pointer(&bounds)), a.backgroundBrush)
		if a.statusBrush != 0 {
			procSetBrushOrg.Call(wp, 0, uintptr(a.band.Top), 0) // the glass's rows start at the band's top
			procFillRect.Call(wp, uintptr(unsafe.Pointer(&a.band)), a.statusBrush)
		}
		return 1
	case 0x0135: // WM_CTLCOLORBTN: the corners around a themed button's rounded frame are the window's
		if !a.highContrast {
			procSetBkMode.Call(wp, 1) // TRANSPARENT
			return a.backgroundBrush
		}
	case wmCtlColorEdit, wmCtlColorList, wmCtlColorStatic:
		if message == wmCtlColorStatic && a.statusBrush != 0 && (lp == a.status || lp == a.trackLabel) {
			// The label fills with the band's glass from the band's top, so its rows line up.
			at := rect{}
			procGetWindowRect.Call(lp, uintptr(unsafe.Pointer(&at)))
			procMapWindowPoints.Call(0, a.hwnd, uintptr(unsafe.Pointer(&at)), 2)
			procSetBrushOrg.Call(wp, uintptr(-at.Left), uintptr(a.band.Top-at.Top), 0)
			procSetBkMode.Call(wp, 1) // TRANSPARENT
			if a.dark {
				procSetTextColor.Call(wp, 0xf0f0f0)
			}
			return a.statusBrush
		}
		if a.dark && !a.highContrast {
			if message == wmCtlColorStatic {
				procSetBkMode.Call(wp, 1) // TRANSPARENT
			} else {
				procSetBkColor.Call(wp, 0x202020)
			}
			procSetTextColor.Call(wp, 0xf0f0f0)
			return a.backgroundBrush
		}
		if message == wmCtlColorStatic && !a.highContrast {
			procSetBkMode.Call(wp, 1) // TRANSPARENT
			return a.backgroundBrush
		}
	case 0x0024: // WM_GETMINMAXINFO
		m := *(**minMaxInfo)(unsafe.Pointer(&lp))
		m.MinTrackSize = point{X: int32(minWindowWidth * a.scale), Y: int32(float64(minHeight(a.line(), a.need)) * a.scale)}
		return 0
	case wmNotify:
		h := *(**nmhdr)(unsafe.Pointer(&lp))
		switch {
		case h.From == a.list && h.Code == lvnGetDispInfo:
			a.cellText(&(*(**lvDispInfo)(unsafe.Pointer(&lp))).Item)
		case h.From == a.list && h.Code == -12: // NM_CUSTOMDRAW
			return a.customDraw(*(**customDraw)(unsafe.Pointer(&lp)))
		case h.From == a.list && h.Code == nmDblClk:
			a.activateSelected()
		case h.From == a.list && h.Code == -101: // LVN_ITEMCHANGED: the liked date in the status line
			a.noteSelection()
		case h.From == a.tip && h.Code == ttnGetDispInfo:
			a.tipText(*(**tipDispInfo)(unsafe.Pointer(&lp)))
		}
		return 0
	case wmInitMenuPopup:
		if !a.highContrast {
			info := menuInfo{Size: uint32(unsafe.Sizeof(menuInfo{})), Mask: 0x2, Back: a.menuBack} // MIM_BACKGROUND
			procSetMenuInfo.Call(wp, uintptr(unsafe.Pointer(&info)))
		}
		a.fillMenu(wp)
		return 0
	case 0x002c: // WM_MEASUREITEM: a menu bar title or a menu item drawn here
		m := *(**measureItem)(unsafe.Pointer(&lp))
		switch {
		case m.CtlType != 1: // ODT_MENU only
		case m.ItemData >= menuItemBase:
			a.measureMenuItem(m)
			return 1
		case int(m.ItemData) < len(a.menuTitles):
			r := a.menuText(0, int(m.ItemData), rect{}, 0x400) // DT_CALCRECT
			m.ItemWidth, m.ItemHeight = uint32(r.Right)+uint32(12*a.scale), uint32(r.Bottom)
			return 1
		}
	case wmDrawItem:
		d := *(**drawItem)(unsafe.Pointer(&lp))
		switch {
		case d.CtlType == 5 && d.CtlID == idCover: // ODT_STATIC
			a.drawCover(d)
			return 1
		case d.CtlType == 5 && d.CtlID == idPrivateMark: // the private session's eye struck through
			procFillRect.Call(d.DC, uintptr(unsafe.Pointer(&d.Rect)), a.backgroundBrush)
			text, _, _ := procGetSysColor.Call(8) // COLOR_WINDOWTEXT
			if a.dark && !a.highContrast {
				text = 0xf0f0f0
			}
			old, _, _ := procSelectObject.Call(d.DC, a.iconFont)
			procSetBkMode.Call(d.DC, 1)
			procSetTextColor.Call(d.DC, text)
			glyph, _ := syscall.UTF16PtrFromString(privateGlyph)
			procDrawText.Call(d.DC, uintptr(unsafe.Pointer(glyph)), 1, uintptr(unsafe.Pointer(&d.Rect)), 0x25) // DT_CENTER | DT_VCENTER | DT_SINGLELINE
			procSelectObject.Call(d.DC, old)
			return 1
		case d.CtlType == 5 && d.CtlID == idVolumeIcon: // the speaker
			procFillRect.Call(d.DC, uintptr(unsafe.Pointer(&d.Rect)), a.backgroundBrush)
			text, _, _ := procGetSysColor.Call(8) // COLOR_WINDOWTEXT
			if a.dark && !a.highContrast {
				text = 0xf0f0f0
			}
			old, _, _ := procSelectObject.Call(d.DC, a.iconFont)
			procSetBkMode.Call(d.DC, 1)
			procSetTextColor.Call(d.DC, text)
			glyph, _ := syscall.UTF16PtrFromString("")                                                        // Volume
			procDrawText.Call(d.DC, uintptr(unsafe.Pointer(glyph)), 1, uintptr(unsafe.Pointer(&d.Rect)), 0x25) // DT_CENTER | DT_VCENTER | DT_SINGLELINE
			procSelectObject.Call(d.DC, old)
			return 1
		case d.CtlType == 1 && d.ItemData >= menuItemBase: // ODT_MENU
			a.drawMenuItem(d)
			return 1
		case d.CtlType == 1 && int(d.ItemData) < len(a.menuTitles):
			back, _, _ := procGetSysColor.Call(5) // the bar is the window's color
			if a.dark {
				back = 0x202020
			}
			if d.ItemState&(0x1|0x40) != 0 { // ODS_SELECTED, ODS_HOTLIGHT
				back = a.menuColors()[1]
			}
			brush, _, _ := procCreateBrush.Call(back)
			procFillRect.Call(d.DC, uintptr(unsafe.Pointer(&d.Rect)), brush)
			procDeleteObject.Call(brush)
			flags := uintptr(0x25)      // DT_CENTER | DT_VCENTER | DT_SINGLELINE
			if d.ItemState&0x100 != 0 { // ODS_NOACCEL
				flags |= 0x100000 // DT_HIDEPREFIX
			}
			a.menuText(d.DC, int(d.ItemData), d.Rect, flags)
			return 1
		}
	case 0x0085, 0x0086: // WM_NCPAINT, WM_NCACTIVATE: the line under a dark menu bar
		r, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wp, lp)
		if a.dark && !a.highContrast {
			var c, w rect
			procGetClientRect.Call(hwnd, uintptr(unsafe.Pointer(&c)))
			procMapWindowPoints.Call(hwnd, 0, uintptr(unsafe.Pointer(&c)), 2)
			procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&w)))
			line := rect{c.Left - w.Left, c.Top - w.Top - 1, c.Right - w.Left, c.Top - w.Top}
			dc, _, _ := procGetWindowDC.Call(hwnd)
			procFillRect.Call(dc, uintptr(unsafe.Pointer(&line)), a.backgroundBrush)
			procReleaseDC.Call(hwnd, dc)
		}
		return r
	case wmContextMenu:
		if wp == a.list {
			a.contextMenu(lp)
			return 0
		}
	case wmAppCommand:
		switch (lp >> 16) & 0x0fff {
		case 11: // APPCOMMAND_MEDIA_NEXTTRACK
			a.command(idNext)
		case 12: // PREVIOUSTRACK
			a.command(idPrev)
		case 13: // STOP
			a.command(idStop)
		case 14, 46, 47: // PLAY_PAUSE, PLAY, PAUSE
			a.command(idPlayPause)
		default:
			r, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wp, lp)
			return r
		}
		return 1
	case wmCommand:
		if a.closed.Load() {
			return 0
		}
		id := int(wp & 0xffff)
		notify := int((wp >> 16) & 0xffff)
		if notify == thbnClicked && lp == 0 {
			a.thumbCommand(id)
			return 0
		}
		if id == idVolumeIcon && notify == 1 { // STN_DBLCLK on the speaker: back to 100% (the curve is cubic)
			procSendMessage.Call(a.volume, tbmSetPos, 1, 100)
			a.sendVolume(1)
			return 0
		}
		if lp != 0 && notify != 0 { // a control's notification (the field's EN_*), not a click
			return 0
		}
		a.command(id)
		return 0
	case 0x0120: // WM_MENUCHAR: Alt+letter for the menu bar's titles, which have no text when drawn dark
		if lp == a.menuBar {
			if i := menuIndex(a.menuTitles, rune(wp&0xffff)); i >= 0 {
				return 2<<16 | uintptr(i) // MNC_EXECUTE
			}
		}
	case wmHScroll:
		switch lp {
		case a.seek:
			switch wp & 0xffff {
			case tbThumbTrack:
				a.seeking = true
			case tbEndTrack:
				a.seeking = false
				pos, _, _ := procSendMessage.Call(a.seek, tbmGetPos, 0, 0)
				if engine.NowRefusal(engine.ActSeek) != "" { // a station has no position: the bar goes back
					procSendMessage.Call(a.seek, tbmSetPos, 1, 0)
					break
				}
				ms := seekMS(int64(pos), engine.DurationMS())
				a.background(false, func() func() { engine.Seek(ms); return nil }) // routed: waits for the device
				a.setTick(500)
			}
		case a.volume:
			pos, _, _ := procSendMessage.Call(a.volume, tbmGetPos, 0, 0)
			a.sendVolume(float64(pos) / 100)
			procSendMessage.Call(a.tip, 0x041D, 0, 0) // TTM_UPDATE: the shown tip follows the drag ("Volume 80%")
		}
		return 0

	case wmTimer:
		if !a.closed.Load() {
			a.refreshPlayer()
			a.followFavorites()
			a.showPrivateMark() // the engine's flag, whoever switched it
		}
		return 0
	case wmUpdates:
		for !a.closed.Load() {
			select {
			case f := <-a.updates:
				f()
			default:
				return 0
			}
		}
		return 0
	case wmClose:
		if !a.closed.CompareAndSwap(false, true) {
			return 0
		}
		a.setTick(0)
		a.savePlacement()
		go func() {
			// A Connect device plays on; the engine's services end (the queue's place kept,
			// Connect's goodbye sent), and with them the player.
			if engine.ConnectedDevice() == "" {
				engine.Stop()
			}
			engine.Shutdown()
			procPostMessage.Call(hwnd, wmShutdownDone, 0, 0)
		}()
		time.AfterFunc(3*time.Second, func() { procPostMessage.Call(hwnd, wmShutdownDone, 0, 0) })
		return 0
	case wmShutdownDone:
		if !a.destroyed {
			a.destroyed = true
			procDestroyWindow.Call(hwnd)
		}
		return 0
	case wmDestroy:
		a.removeTray()
		a.setTick(0)
		if a.font != 0 {
			procDeleteObject.Call(a.font)
		}
		if a.dark && a.backgroundBrush != 0 {
			procDeleteObject.Call(a.backgroundBrush)
		}
		procPostQuitMessage.Call(0)
		return 0
	}
	r, _, _ := procDefWindowProc.Call(hwnd, uintptr(message), wp, lp)
	return r
}

// setTick runs the refresh timer every ms milliseconds, or stops it at 0. Minimized, the
// playing tick slows to 1 s (the episode list's advance and the title still need it) and
// the idle one stops.
func (a *app) setTick(ms int) {
	switch {
	case a.hwnd == 0:
		ms = 0
	case a.minimized && ms == 500:
		ms = 1000
	case a.minimized && ms != 1000:
		ms = 0
	}
	if ms == a.tick {
		return
	}
	if ms == 0 {
		procKillTimer.Call(a.hwnd, 1)
	} else {
		procSetTimer.Call(a.hwnd, 1, uintptr(ms), 0)
		a.idleTicks = 0
	}
	a.tick = ms
}

func (a *app) createControls(arl string) {
	labels := mnemonics(translated())
	a.menuTitles = nil
	for _, l := range labels[:len(menuKeys)] {
		a.menuTitles = append(a.menuTitles, l[0])
	}
	a.labels = map[int][]string{}
	for i, b := range buttons {
		a.labels[b.id] = labels[len(menuKeys)+i]
	}
	a.menuBar, _, _ = procCreateMenu.Call()
	for i, m := range []*uintptr{&a.menuPlayback, &a.menuGo, &a.menuApp} {
		*m, _, _ = procCreatePopupMenu.Call()
		a.appendItem(a.menuBar, mfPopup, *m, a.menuTitles[i])
	}
	procSetMenu.Call(a.hwnd, a.menuBar)
	for _, id := range navIDs {
		a.button(id)
	}
	editStyle := uintptr(wsTabStop | esAutoHScroll) // its frame is drawn in editSubclass
	if arl == "" {
		editStyle |= esPassword
	}
	a.edit = a.control("EDIT", "", editStyle, idSearch)
	a.editProc = windows.NewCallback(func(h, m, wp, lp, id, ref uintptr) uintptr { return a.editSubclass(h, uint32(m), wp, lp) })
	procSetSubclass.Call(a.edit, a.editProc, 1, 0)
	if arl == "" {
		a.setEditCue(i18n.T("Paste your Deezer ARL"))
	} else {
		a.setEditCue(i18n.T("Search Deezer…"))
	}
	a.button(idSearchGo)
	a.list = a.control("SysListView32", "", wsBorder|wsTabStop|lvsList, idList)
	procSendMessage.Call(a.list, lvmSetExStyle, 0x14020, 0x14020) // FULLROWSELECT, LABELTIP (full text of a cut cell), DOUBLEBUFFER
	for i := range 2 {
		col := lvColumn{Mask: 0x8, SubItem: int32(i)} // LVCF_SUBITEM
		procSendMessage.Call(a.list, lvmInsertColumn, uintptr(i), uintptr(unsafe.Pointer(&col)))
	}
	a.control("STATIC", "", 0xd, idCover)                                // SS_OWNERDRAW: the now-playing cover, decorative
	a.status = a.control("STATIC", "", ssEndEllipsis, idStatus)          // a long message ends in "…"; the live region reads it whole
	a.control("STATIC", i18n.T("Private session"), 0x10d, idPrivateMark) // SS_OWNERDRAW | SS_NOTIFY (for its tooltip)
	a.showPrivateMark()
	a.liveStatus()
	a.trackLabel = a.control("STATIC", "", ssEndEllipsis|ssNotify, idTrack) // a click shows the format (formatMenu)
	a.setTrackText(i18n.T("Nothing playing."))
	a.seek = a.control("msctls_trackbar32", "", wsTabStop|tbsNoTicks, idSeek)
	procSendMessage.Call(a.seek, tbmSetRange, 1, uintptr(1000<<16))
	for _, id := range bottomIDs {
		a.button(id)
	}
	// A speaker drawn from the icon font; its text is the slider's name for screen readers,
	// which take a slider's name from the label before it.
	a.control("STATIC", i18n.T("Volume"), 0x10d, idVolumeIcon) // SS_OWNERDRAW | SS_NOTIFY (for its tooltip)
	a.volume = a.control("msctls_trackbar32", "", wsTabStop|tbsNoTicks, idVolume)
	procSendMessage.Call(a.volume, tbmSetRange, 1, uintptr(100<<16))
	procSendMessage.Call(a.volume, tbmSetPos, 1, 100)
	tc, _ := syscall.UTF16PtrFromString("tooltips_class32")
	a.tip, _, _ = procCreateWindow.Call(0x8, uintptr(unsafe.Pointer(tc)), 0, 0x80000003, 0, 0, 0, 0, a.hwnd, 0, 0, 0) // WS_EX_TOPMOST; WS_POPUP | TTS_ALWAYSTIP | TTS_NOPREFIX
	procSendMessage.Call(a.tip, 0x0418, 0, uintptr(360*a.scale))                                                      // TTM_SETMAXTIPWIDTH
	for id, text := range tipTexts() {
		a.addTip(a.child(id), text)
	}
	a.applyControlTheme()
	a.applySystemFont()
	a.layout(920, 660)
}

// tipTexts are the buttons' and the field's tooltips; the sliders' come with their value
// (tipText). Most reuse the terminal app's help lines, which are lower case.
func tipTexts() map[int]string {
	t, up := i18n.T, func(key string) string { return capFirst(i18n.T(key)) }
	return map[int]string{
		idHome: t("Top tracks") + " · " + up("your playlists"), idLiked: t("Liked Songs"), idPlaylists: up("your playlists"),
		idFlow: up("non-stop mix"), idCharts: up("top tracks, albums & artists"), idPodcasts: up("search shows & episodes"), idRadio: t("Live radio"),
		idRecent: t("Recently played"),
		idSearch: up("search Deezer") + " (Ctrl+F)", idSearchGo: up("tracks, albums, artists, playlists"),
		idPrev: t("Previous") + " (Ctrl+←)", idPlayPause: up("play / pause"), idNext: t("Next track") + " (Ctrl+→)",
		idQueue: up("queue view"), idLyrics: up("lyrics"),
		idVolumeIcon: "", idVolume: "", idSeek: "", idPrivateMark: t("Private session: nothing is recorded"),
	}
}

func capFirst(s string) string {
	r := []rune(s)
	if len(r) > 0 {
		r[0] = unicode.ToUpper(r[0])
	}
	return string(r)
}

// addTip gives control h a tooltip: text, or "" for one asked for as it shows (tipText).
func (a *app) addTip(h uintptr, text string) {
	ti := toolInfo{Size: uint32(unsafe.Sizeof(toolInfo{})), Flags: 0x11, Hwnd: a.hwnd, ID: h, Text: ^uintptr(0)} // TTF_IDISHWND | TTF_SUBCLASS; LPSTR_TEXTCALLBACK
	if text != "" {
		p, _ := syscall.UTF16PtrFromString(text)
		ti.Text = uintptr(unsafe.Pointer(p))
	}
	procSendMessage.Call(a.tip, 0x0432, 0, uintptr(unsafe.Pointer(&ti))) // TTM_ADDTOOLW
}

// tipText answers TTN_GETDISPINFO for the sliders: the volume or the position.
func (a *app) tipText(d *tipDispInfo) {
	var s string
	switch d.Hdr.ID {
	case a.volume, a.child(idVolumeIcon):
		v, _, _ := procSendMessage.Call(a.volume, tbmGetPos, 0, 0)
		s = i18n.Tf("Volume %d%%", int(v))
	case a.seek:
		s = times(engine.PositionMS(), engine.DurationMS())
		if a.nowTrack.Live {
			s = liveTimes(false)
		}
	default:
		return
	}
	copy(d.Buf[:len(d.Buf)-1], windows.StringToUTF16(s))
	d.Text = &d.Buf[0]
}

func (a *app) applyControlTheme() {
	var theme *uint16
	dark := a.dark && !a.highContrast
	if dark {
		theme, _ = syscall.UTF16PtrFromString("DarkMode_Explorer")
	}
	for id := idSearch; id <= idVolumeIcon; id++ {
		if h := a.child(id); h != 0 {
			procSetWindowTheme.Call(h, uintptr(unsafe.Pointer(theme)), 0)
		}
	}
	procSetWindowTheme.Call(a.tip, uintptr(unsafe.Pointer(theme)), 0)
	back, text := uintptr(0x202020), uintptr(0xf0f0f0)
	if !dark {
		back, _, _ = procGetSysColor.Call(5) // COLOR_WINDOW
		text, _, _ = procGetSysColor.Call(8) // COLOR_WINDOWTEXT
	}
	procSendMessage.Call(a.list, lvmSetBkColor, 0, back)
	procSendMessage.Call(a.list, lvmSetTextBkColor, 0, back)
	procSendMessage.Call(a.list, lvmSetTextColor, 0, text)
	if a.thumbs != 0 {
		a.placeholder()
		procInvalidateRect.Call(a.child(idCover), 0, 0)
	}
	// The menu bar's titles are drawn here in the UI font, and in dark mode on a dark bar,
	// which Windows never draws; the menus' items too (appendItem), on menuBack.
	if a.menuBack != 0 {
		procDeleteObject.Call(a.menuBack)
	}
	a.menuBack, _, _ = procCreateBrush.Call(a.menuColors()[0])
	for i, sub := range []uintptr{a.menuPlayback, a.menuGo, a.menuApp} {
		flags, data := uintptr(mfByPosition|mfPopup), uintptr(i)
		if !a.highContrast {
			flags |= 0x100 // MF_OWNERDRAW
		} else {
			p, _ := syscall.UTF16PtrFromString(a.menuTitles[i])
			data = uintptr(unsafe.Pointer(p))
		}
		procModifyMenu.Call(a.menuBar, uintptr(i), flags, sub, data)
	}
	info := menuInfo{Size: uint32(unsafe.Sizeof(menuInfo{})), Mask: 0x2} // MIM_BACKGROUND
	if !a.highContrast {
		info.Back = a.backgroundBrush
	}
	procSetMenuInfo.Call(a.menuBar, uintptr(unsafe.Pointer(&info)))
	procDrawMenuBar.Call(a.hwnd)
}

func (a *app) control(class, text string, style uintptr, id int) uintptr {
	cp, _ := syscall.UTF16PtrFromString(class)
	tp, _ := syscall.UTF16PtrFromString(text)
	h, _, _ := procCreateWindow.Call(0, uintptr(unsafe.Pointer(cp)), uintptr(unsafe.Pointer(tp)), wsChild|wsVisible|style,
		0, 0, 10, 10, a.hwnd, uintptr(id), 0, 0)
	return h
}

// setIcons gives the window its small icon (title bar, small taskbar) and its big one (taskbar,
// Alt+Tab) at the window's DPI, each from the frame of the icon drawn for that size (16, 20, 24,
// 32, 40, 48, 64 px...; the small sizes have their own cut), not one frame scaled by Windows.
func (a *app) setIcons() {
	inst, _, _ := procGetModule.Call(0)
	dpi := uintptr(96*a.scale + 0.5)
	for which, metric := range [2]uintptr{49, 11} { // ICON_SMALL: SM_CXSMICON; ICON_BIG: SM_CXICON
		size, _, _ := procMetricsForDpi.Call(metric, dpi)
		var icon uintptr
		if hr, _, _ := procLoadIconScaled.Call(inst, 1, size, size, uintptr(unsafe.Pointer(&icon))); hr != 0 || icon == 0 {
			continue
		}
		procSendMessage.Call(a.hwnd, 0x0080, uintptr(which), icon) // WM_SETICON
		if a.windowIcons[which] != 0 {
			procDestroyIcon.Call(a.windowIcons[which])
		}
		a.windowIcons[which] = icon
	}
}

// uiFont is the UI font at dpi: the system message font, or the menu font when Windows' Text size
// made that larger, a little larger than the system's, in Inter where it is loaded.
func uiFont(dpi uintptr, inter bool) (logFont, bool) {
	metrics := nonClientMetrics{Size: uint32(unsafe.Sizeof(nonClientMetrics{}))}
	if ok, _, _ := procSystemInfoDpi.Call(spiGetNCM, uintptr(metrics.Size), uintptr(unsafe.Pointer(&metrics)), 0, dpi); ok == 0 {
		return logFont{}, false
	}
	if metrics.MenuFont.Height < metrics.MessageFont.Height { // negative: character heights
		metrics.MessageFont.Height = metrics.MenuFont.Height
	}
	metrics.MessageFont.Height = metrics.MessageFont.Height * 11 / 10
	if inter {
		metrics.MessageFont.FaceName = [32]uint16{}
		copy(metrics.MessageFont.FaceName[:], windows.StringToUTF16("Inter PD"))
	}
	return metrics.MessageFont, true
}

// applySystemFont builds the UI font from the system message font at the window's DPI,
// in Inter where it is loaded, and measures it for the field's height and the list's column.
func (a *app) applySystemFont() {
	if a.hwnd == 0 || a.scale == 0 {
		return
	}
	lf, ok := uiFont(uintptr(96*a.scale), a.inter)
	if !ok {
		return
	}
	font, _, _ := procCreateFont.Call(uintptr(unsafe.Pointer(&lf)))
	if font == 0 {
		return
	}
	var tm [16]int32 // TEXTMETRICW: tmHeight first, tmAveCharWidth sixth
	dc, _, _ := procGetDC.Call(a.hwnd)
	old, _, _ := procSelectObject.Call(dc, font)
	procGetTextMetrics.Call(dc, uintptr(unsafe.Pointer(&tm[0])))
	procSelectObject.Call(dc, old)
	procReleaseDC.Call(a.hwnd, dc)
	a.textH = int(tm[0])
	prev := a.font
	a.font = font
	a.need = buttonNeeds(a.labels, func(s string) int { return int(float64(a.textWidth(s))/a.scale + 0.5) })
	for id := idSearch; id <= idVolumeIcon; id++ {
		if h := a.child(id); h != 0 {
			procSendMessage.Call(h, wmSetFont, font, 1)
		}
	}
	procSendMessage.Call(a.tip, wmSetFont, font, 0)
	procSetWindowPos.Call(a.edit, 0, 0, 0, 0, 0, 0x27) // NOSIZE | NOMOVE | NOZORDER | FRAMECHANGED: recenter for the new font
	bold := lf
	bold.Weight = 700
	if f, _, _ := procCreateFont.Call(uintptr(unsafe.Pointer(&bold))); f != 0 {
		if a.boldFont != 0 {
			procDeleteObject.Call(a.boldFont)
		}
		a.boldFont = f
	}
	small := lf
	small.Height = lf.Height * 85 / 100
	small.Italic = 1
	if f, _, _ := procCreateFont.Call(uintptr(unsafe.Pointer(&small))); f != 0 {
		if a.latinFont != 0 {
			procDeleteObject.Call(a.latinFont)
		}
		a.latinFont = f
	}
	a.makeImageLists()
	if prev != 0 {
		procDeleteObject.Call(prev)
	}
	icon := lf
	icon.Height = icon.Height * 4 / 3
	icon.FaceName = [32]uint16{}
	copy(icon.FaceName[:], windows.StringToUTF16("Segoe MDL2 Assets"))
	if f, _, _ := procCreateFont.Call(uintptr(unsafe.Pointer(&icon))); f != 0 {
		if a.iconFont != 0 {
			procDeleteObject.Call(a.iconFont)
		}
		a.iconFont = f
	}
}

func (a *app) button(id int) uintptr {
	return a.control("BUTTON", a.labels[id][0], wsTabStop|bsPushButton, id)
}

// buttonPad is a push button's width besides its text (its frame and inner margins), in logical pixels.
const buttonPad = 16

// buttonNeeds is each push button's width for its longest text, from measure (a text's width
// in logical pixels in the UI font): no button is ever narrower than its label.
func buttonNeeds(labels map[int][]string, measure func(string) int) map[int]int {
	need := map[int]int{}
	for id, texts := range labels {
		for _, s := range texts {
			need[id] = max(need[id], measure(s)+buttonPad)
		}
	}
	return need
}

// navGrid is the navigation's rows and button width at w: as many columns as keep every label
// whole (at most four below 640).
func navGrid(w int, need map[int]int) (rows, cols, width int) {
	cols = len(navIDs)
	if w < 640 {
		cols = 4
	}
	for ; cols > 1; cols-- {
		width = (w - 2*6 - 4*(cols-1)) / cols
		fits := true
		for _, id := range navIDs {
			fits = fits && need[id] <= width
		}
		if fits {
			break
		}
	}
	width = (w - 2*6 - 4*(cols-1)) / cols
	return (len(navIDs) + cols - 1) / cols, cols, width
}

// bottomGrid is the transport row's rows, buttons per row and button width at w: one row while
// the buttons, the speaker and a 60-pixel volume fit side by side, else as many rows as they need.
func bottomGrid(w int, need map[int]int) (rows, perRow, cell int) {
	n := len(bottomIDs)
	widest := 0
	for _, id := range bottomIDs {
		widest = max(widest, need[id])
	}
	for rows = 1; rows < n; rows++ {
		perRow = (n + rows - 1) / rows
		cell = max(widest, min(96, (w-2*6-4*perRow-22)/(perRow+1)))
		if 2*6+perRow*(cell+4)+22+60 <= w {
			return rows, perRow, cell
		}
	}
	return n, 1, max(widest, min(96, w-2*6-4-22-60))
}

// layoutBoxes places every control in a client area of w x h logical pixels at a font line of
// line; need is each push button's width for its text (buttonNeeds).
func layoutBoxes(w, h, line int, need map[int]int) map[int]box {
	b := map[int]box{}
	margin, gap := 6, 4
	button, status, row := line+8, line+1, line+6 // 24, 17 and 22 at the default line of 16
	navRows, cols, navW := navGrid(w, need)
	for i, id := range navIDs {
		b[id] = box{margin + i%cols*(navW+gap), margin + i/cols*(button+gap), navW, button}
	}
	searchY := margin + navRows*(button+gap)
	buttonW := max(72, need[idSearchGo])
	editW := w - 2*margin - buttonW - gap
	b[idSearch] = box{margin, searchY, editW, button}
	b[idSearchGo] = box{margin + editW + gap, searchY, buttonW, button}
	listY := searchY + button + gap
	rows, perRow, cell := bottomGrid(w, need)
	statusY := h - bottomHeight(line, rows)
	b[idList] = box{margin, listY, w - 2*margin, statusY - listY - gap}
	cover := 2*status + 2
	b[idCover] = box{margin, statusY, cover, cover}
	b[idStatus] = box{margin + cover + 6, statusY, w - 2*margin - cover - 6 - status - 4, status}
	b[idPrivateMark] = box{w - margin - status, statusY, status, status}
	b[idTrack] = box{margin + cover + 6, statusY + status + 2, w - 2*margin - cover - 6, status}
	seekY := statusY + cover
	b[idSeek] = box{margin, seekY, w - 2*margin, 14}
	rowY := seekY + 17
	for i, id := range bottomIDs {
		b[id] = box{margin + i%perRow*(cell+gap), rowY + i/perRow*(row+gap), cell, row}
	}
	// The speaker and the volume follow the last row's buttons.
	last := len(bottomIDs) - perRow*(rows-1)
	x, y := margin+last*(cell+gap), rowY+(rows-1)*(row+gap)
	b[idVolumeIcon] = box{x, y, 20, row}
	b[idVolume] = box{x + 22, y, w - margin - x - 22, row}
	return b
}

// line is the UI font's line height in logical pixels, 16 by default.
func (a *app) line() int {
	if a.textH == 0 {
		return 16
	}
	return int(float64(a.textH)/a.scale + 0.5)
}

// bottomHeight is the height from the status line to the window's bottom edge: two status
// lines, the seek bar, the transport rows and the margins (80 at the default line, one row).
func bottomHeight(line, rows int) int { return 2*(line+1) + 2 + 17 + rows*(line+6) + (rows-1)*4 + 5 }

// minHeight is the window's smallest height at its smallest width: 400 at the default line,
// higher by what the rows above and below the list grow with a larger font or longer labels.
func minHeight(line int, need map[int]int) int {
	navRows, _, _ := navGrid(minWindowWidth, need)
	rows, _, _ := bottomGrid(minWindowWidth, need)
	return 6 + navRows*(line+8+4) + (line + 8) + 4 + 4 + 226 + bottomHeight(line, rows)
}
func (a *app) layout(w, h int) {
	if w <= 0 || h <= 0 || a.list == 0 {
		return
	}
	boxes := layoutBoxes(w, h, a.line(), a.need)
	d, _, _ := procBeginDefer.Call(uintptr(len(boxes)))
	for id, b := range boxes {
		if d == 0 {
			return
		}
		x, y, cw, ch := int(float64(b.x)*a.scale), int(float64(b.y)*a.scale), int(float64(b.w)*a.scale), int(float64(b.h)*a.scale)
		flags := uintptr(swpNoZOrder | swpNoActivate)
		if id == idSearch {
			flags |= 0x20 // SWP_FRAMECHANGED: the field recenters its line (editSubclass)
		}
		d, _, _ = procDeferWindowPos.Call(d, a.child(id), 0, uintptr(x), uintptr(y), uintptr(cw), uintptr(ch), flags)
	}
	if d != 0 {
		procEndDefer.Call(d)
	}
	c := boxes[idCover]
	band := rect{0, int32(float64(c.y-2) * a.scale), int32(float64(w) * a.scale), int32(float64(c.y+c.h) * a.scale)}
	resized := band.Bottom-band.Top != a.band.Bottom-a.band.Top
	a.band = band
	if resized {
		a.setStatusTint(a.statusTint) // the glass is made the band's height
	}
	a.setColumns()
}

func (a *app) child(id int) uintptr {
	h, _, _ := procGetDlgItem.Call(a.hwnd, uintptr(id))
	return h
}

func setText(hwnd uintptr, s string) {
	p, _ := syscall.UTF16PtrFromString(s)
	procSetWindowText.Call(hwnd, uintptr(unsafe.Pointer(p)))
}

func (a *app) setStatus(s string) { setText(a.status, s) }

// announce shows the result of something the user did, and has a screen reader read it:
// the status line is a live region (liveStatus).
func (a *app) announce(s string) {
	a.setStatus(s)
	procNotifyWinEvent.Call(0x8019, a.status, objidClient, 0) // EVENT_OBJECT_LIVEREGIONCHANGED
}

// objidClient is OBJID_CLIENT (-4) as a DWORD argument.
const objidClient = ^uintptr(3)

// liveStatus makes the status line a polite live region (UI Automation's LiveSetting,
// set through IAccPropServices::SetHwndProp as in Microsoft's Win32 sample), so a
// screen reader reads it when announce raises EVENT_OBJECT_LIVEREGIONCHANGED.
func (a *app) liveStatus() {
	clsid := windows.GUID{Data1: 0xb5f8350b, Data2: 0x0548, Data3: 0x48b1, Data4: [8]byte{0xa6, 0xee, 0x88, 0xbd, 0x00, 0xb4, 0xa5, 0xe7}}
	iid := windows.GUID{Data1: 0x6e26e776, Data2: 0x04f0, Data3: 0x495d, Data4: [8]byte{0x80, 0xe4, 0x33, 0x30, 0x35, 0x2e, 0x31, 0x69}}
	live := windows.GUID{Data1: 0xc12bcd8e, Data2: 0x2a8e, Data3: 0x4950, Data4: [8]byte{0x8a, 0xe7, 0x36, 0x25, 0x11, 0x1d, 0x58, 0xeb}}
	var svc uintptr
	if hr, _, _ := procCoCreateInstance.Call(uintptr(unsafe.Pointer(&clsid)), 0, 1, uintptr(unsafe.Pointer(&iid)), uintptr(unsafe.Pointer(&svc))); hr != 0 {
		return
	}
	object := *(**[1]*[7]uintptr)(unsafe.Pointer(&svc)) // a COM object starts with its method table
	setHwndProp := object[0][6]                         // after IUnknown, SetPropValue, SetPropServer, ClearProps
	if unsafe.Sizeof(uintptr(0)) == 4 {                 // 386: the GUID and the VARIANT go by value, word by word
		g := (*[4]uint32)(unsafe.Pointer(&live))
		syscall.SyscallN(setHwndProp, svc, a.status, objidClient, 0, uintptr(g[0]), uintptr(g[1]), uintptr(g[2]), uintptr(g[3]), 3, 0, 1, 0) // VARIANT{VT_I4, Polite}
	} else { // amd64: both by reference
		v := [3]uint64{3, 1, 0} // VT_I4; Polite
		syscall.SyscallN(setHwndProp, svc, a.status, objidClient, 0, uintptr(unsafe.Pointer(&live)), uintptr(unsafe.Pointer(&v)))
	}
}

func (a *app) setTrackText(s string) {
	if s != a.trackText {
		a.trackText = s
		setText(a.trackLabel, s)
	}
}

// setTitle names the playing track in the window title (taskbar, Alt+Tab).
func (a *app) setTitle() {
	if a.current == "" {
		setText(a.hwnd, titleText)
	} else {
		setText(a.hwnd, a.current+" · "+titleText)
	}
}

// boolArg is b as a Win32 BOOL argument.
func boolArg(b bool) uintptr {
	if b {
		return 1
	}
	return 0
}

// toInts is the engine's choice values as whole numbers.
func toInts(fs []float64) []int {
	out := make([]int, len(fs))
	for i, f := range fs {
		out[i] = int(f)
	}
	return out
}
