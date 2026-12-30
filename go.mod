module github.com/Scharkenberg/PurpleDisc/v4

go 1.27

require (
	charm.land/bubbles/v2 v2.2.2
	charm.land/bubbletea/v2 v2.4.1
	charm.land/lipgloss/v2 v2.1.1
	github.com/Microsoft/go-winio v0.6.4
	github.com/bogem/id3v2/v2 v2.1.4
	github.com/charmbracelet/colorprofile v0.4.3
	github.com/charmbracelet/x/ansi v0.12.2
	github.com/charmbracelet/x/term v0.2.2
	github.com/ebitengine/oto/v3 v3.5.1
	github.com/gen2brain/malgo v0.11.28
	github.com/go-flac/flacpicture v0.3.0
	github.com/go-flac/flacvorbis v0.2.0
	github.com/go-flac/go-flac v1.0.0
	github.com/godbus/dbus/v5 v5.2.4
	github.com/mewkiz/flac v1.0.14
	github.com/skip2/go-qrcode v0.0.0-20200617195104-da1b6568686e
	golang.org/x/crypto v0.62.0
	golang.org/x/exp v0.0.0-20261211212107-2c960c75c82f
	golang.org/x/net v0.65.0
	golang.org/x/sys v0.51.0
	golang.org/x/text v0.45.0
)

require (
	github.com/atotto/clipboard v0.1.4 // indirect
	github.com/bits-and-blooms/bitset v1.30.1 // indirect
	github.com/charmbracelet/ultraviolet v0.0.0-20261204153200-39a299002c94 // indirect
	github.com/charmbracelet/x/termios v0.1.1 // indirect
	github.com/charmbracelet/x/windows v0.2.2 // indirect
	github.com/clipperhouse/displaywidth v0.11.0 // indirect
	github.com/clipperhouse/uax29/v2 v2.7.0 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/icza/bitio v1.1.0 // indirect
	github.com/jfreymuth/pulse v0.1.3 // indirect
	github.com/lucasb-eyer/go-colorful v1.5.0 // indirect
	github.com/mattn/go-runewidth v0.0.34 // indirect
	github.com/mewkiz/pkg v0.0.0-20261125230257-7bcffafe131e // indirect
	github.com/mewpkg/term v0.0.0-20241026122259-37a80af23985 // indirect
	github.com/muesli/cancelreader v0.2.2 // indirect
	github.com/rivo/uniseg v0.4.8-0.20261110175422-3a370411ca06 // indirect
	github.com/sahilm/fuzzy v0.1.3 // indirect
	github.com/xo/terminfo v1.3.1 // indirect
	golang.org/x/mobile v0.0.0-20261202152028-1141fba19917 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/tools v0.54.0 // indirect
)

// malgo v0.11.28 with the AAudio buffer capacity and the negotiated period exposed:
// third_party/malgo/PATCH.md; scripts/sync-malgo.ps1 moves it to a new release.
replace github.com/gen2brain/malgo => ./third_party/malgo

tool (
	golang.org/x/mobile/cmd/gobind
	golang.org/x/mobile/cmd/gomobile
)
