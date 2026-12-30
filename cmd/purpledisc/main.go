// Command purpledisc is a terminal Deezer client: log in with your ARL, browse liked
// songs, playlists and search, and stream (decrypt, decode and play locally). The ARL
// is sent only to Deezer.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio/cdec"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/impex"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/ui"
	version_ "github.com/Scharkenberg/PurpleDisc/v4/internal/version"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/term"
)

// version defaults to the release number in internal/version and can be
// overridden at build time via -ldflags "-X main.version=...".
var version = version_.Number

// releaseVersion keeps a stamp that starts with a release number ("4.0.0", "v4.0.0-4-gabc").
// Anything else, such as a bare commit hash from an untagged checkout, follows the release
// number, so the update check never reads it as 0.0.0 and offers an older release.
func releaseVersion(v string) string {
	s := strings.TrimPrefix(v, "v")
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i > 0 && i < len(s) && s[i] == '.' {
		return v
	}
	return version_.Number + " (" + v + ")"
}

func main() {
	saveARL := flag.String("save-arl", "", "save an ARL to arl.txt in the Purple Disc config folder and exit; \"-\" reads it from standard input (pasted, kept off the command line)")
	showVer := flag.Bool("version", false, "print version and exit")
	exportPl := flag.String("export-playlist", "", "export the playlist with this id and exit (see -format, -o)")
	format := flag.String("format", "csv", "export format for -export-playlist: csv, m3u or json")
	outPath := flag.String("o", "", "output file for -export-playlist (default: stdout)")
	importPl := flag.String("import-playlist", "", "import this playlist file (CSV/M3U/plain text) into your Deezer account and exit")
	plTitle := flag.String("playlist-title", "", "title for the playlist created by -import-playlist (default: the file name)")
	screenReader := flag.Bool("screen-reader", false, "screen-reader mode for this run: a short plain-text view, no full-screen redraws")
	licenses := flag.Bool("licenses", false, "print the licenses of the code built into this program and exit")
	flag.Parse()
	version = releaseVersion(version)

	if *showVer {
		fmt.Println("purpledisc", version)
		return
	}
	if *licenses {
		fmt.Print("Code from FAAD2 is copyright (c) Nero AG, www.nero.com. FAAD2's license:\n\n", cdec.FAAD2License,
			"\n\nFAAC's license (its AAC decoder and resampler):\n\n", cdec.FAACLicense)
		return
	}

	if *saveARL != "" {
		arl := *saveARL
		if arl == "-" { // from standard input: pasted unechoed in a terminal, else piped
			if term.IsTerminal(os.Stdin.Fd()) {
				fmt.Fprint(os.Stderr, "Paste your ARL and press Enter: ")
				b, _ := term.ReadPassword(os.Stdin.Fd())
				fmt.Fprintln(os.Stderr)
				arl = string(b)
			} else {
				b, _ := io.ReadAll(io.LimitReader(os.Stdin, 4096))
				arl = string(b)
			}
			if arl = strings.TrimSpace(arl); arl == "" {
				fmt.Fprintln(os.Stderr, "save-arl: no ARL given")
				os.Exit(1)
			}
		}
		if err := ui.SaveARL(arl); err != nil {
			fmt.Fprintln(os.Stderr, "save-arl:", err)
			os.Exit(1)
		}
		fmt.Println("ARL saved.")
		return
	}

	if *exportPl != "" {
		if err := runExportPlaylist(*exportPl, *format, *outPath); err != nil {
			fmt.Fprintln(os.Stderr, "export-playlist:", err)
			os.Exit(1)
		}
		return
	}

	if *importPl != "" {
		if err := runImportPlaylist(*importPl, *plTitle); err != nil {
			fmt.Fprintln(os.Stderr, "import-playlist:", err)
			os.Exit(1)
		}
		return
	}

	// File logging (level via $PURPLEDISC_LOG), never to stdout so the TUI is unaffected.
	// If the log file cannot be opened, logs are discarded. The file stays open until exit.
	if base, err := os.UserConfigDir(); err == nil {
		_ = pdlog.OpenFile(filepath.Join(base, "purpledisc"))
	}
	pdlog.Info("purpledisc %s starting", version)

	// From here on an installer can ask this copy to quit: before the program runs (at the
	// ARL prompt) it just exits, so that the install folder can be replaced.
	var program atomic.Pointer[tea.Program]
	quitOnInstall(func() {
		if p := program.Load(); p != nil {
			p.Quit()
		} else {
			os.Exit(0)
		}
	})

	arl := ui.LoadARL()
	if arl == "" {
		fmt.Fprintln(os.Stderr, "No ARL found. Set $DEEZER_ARL or run:")
		fmt.Fprintln(os.Stderr, "  purpledisc -save-arl -   (then paste it)")
		fmt.Fprintln(os.Stderr, "\nYour ARL is the 'arl' cookie from an authenticated deezer.com session.")
		// In a terminal (a Start menu shortcut opens one that closes on exit) it can be
		// pasted here instead; it isn't echoed.
		if term.IsTerminal(os.Stdin.Fd()) {
			fmt.Fprint(os.Stderr, "\nPaste your ARL and press Enter (Enter alone quits): ")
			b, _ := term.ReadPassword(os.Stdin.Fd())
			fmt.Fprintln(os.Stderr)
			if arl = strings.TrimSpace(string(b)); arl != "" {
				if err := ui.SaveARL(arl); err != nil {
					fmt.Fprintln(os.Stderr, "save-arl:", err)
				}
			}
		}
		if arl == "" {
			os.Exit(1)
		}
	}

	// Set the UI language before building the model (some strings, e.g. the
	// search placeholder, are captured at construction). The persisted language
	// wins; an empty setting means auto-detect from the locale environment.
	if lang := config.LoadLanguage(); lang != "" {
		i18n.SetLocale(lang)
	} else {
		i18n.SetLocale(i18n.DetectLocale())
	}

	ui.Version = version
	model := ui.New(arl) // signs in through the engine, which plays and serves for it

	// Screen-reader mode draws inline without mouse reporting. Otherwise the
	// full-screen view with mouse cell-motion: wheel scrolling, click-to-select/activate
	// and progress-bar seeking (see internal/ui/mouse.go).
	sr := *screenReader || ui.ScreenReaderAtStart()
	model.SetScreenReader(sr)
	p := tea.NewProgram(model) // the view asks for the full screen and the mouse (ui.Model.View)
	program.Store(p)
	model.StartMedia(p.Send) // OS media controls (MPRIS on Linux)
	_, err := p.Run()
	// Save the resume point and history and close services however the program
	// ended: a quit key, SIGTERM or a recovered panic.
	model.Shutdown()
	if err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
	if model.SignedOut() {
		fmt.Println(i18n.T("Signed out."))
		if os.Getenv("DEEZER_ARL") != "" {
			fmt.Println(i18n.T("DEEZER_ARL is still set: remove it to stay signed out."))
		}
	}
}

// impexLogin logs in with the saved ARL exactly like the TUI does, with clear
// errors when there is no (working) ARL.
func impexLogin() (*deezer.Client, error) {
	arl := ui.LoadARL()
	if arl == "" {
		return nil, errors.New("not logged in — set $DEEZER_ARL or run: purpledisc -save-arl -")
	}
	client := deezer.New(arl)
	if err := client.Login(); err != nil {
		if errors.Is(err, deezer.ErrARLExpired) {
			return nil, errors.New("your ARL has expired; save a new one with purpledisc -save-arl -")
		}
		return nil, fmt.Errorf("login: %w", err)
	}
	return client, nil
}

// runExportPlaylist implements -export-playlist: fetch the playlist and write
// it as CSV (Exportify style), extended M3U or JSON to -o (default stdout).
func runExportPlaylist(id, format, outPath string) error {
	export := map[string]func(io.Writer, string, []deezer.Track) error{
		"csv": impex.ExportCSV, "m3u": impex.ExportM3U, "json": impex.ExportJSON,
	}[format]
	if export == nil { // before signing in or touching -o
		return fmt.Errorf("unknown -format %q (want csv, m3u or json)", format)
	}
	client, err := impexLogin()
	if err != nil {
		return err
	}
	tracks, err := client.PlaylistTracks(id)
	if err != nil {
		return fmt.Errorf("fetch playlist %s: %w", id, err)
	}
	// The tracks endpoint doesn't return the title; look it up in the user's
	// own playlists (the common case) and fall back to a generic name.
	name := "Playlist " + id
	if ps, perr := client.Playlists(); perr == nil {
		for _, p := range ps {
			if p.ID == id {
				name = p.Name
				break
			}
		}
	}
	if outPath == "" {
		return export(os.Stdout, name, tracks)
	}
	// A temp file beside -o, renamed over it only when the whole export is written: a
	// failure never leaves the old file truncated or half written.
	f, err := os.CreateTemp(filepath.Dir(outPath), filepath.Base(outPath)+".*.tmp")
	if err != nil {
		return err
	}
	err = export(f, name, tracks)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(f.Name(), outPath)
	}
	if err != nil {
		_ = os.Remove(f.Name())
		return err
	}
	fmt.Printf("Exported %d tracks of %q to %s\n", len(tracks), name, outPath)
	return nil
}

// runImportPlaylist implements -import-playlist: parse the file, resolve every
// row against Deezer (ISRC first, then fuzzy artist+title) with per-row
// progress, create the playlist, and summarize what didn't match.
func runImportPlaylist(path, title string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	rows, err := impex.ParseCSV(f)
	_ = f.Close() // read-only file; a Close error here is not actionable
	if err != nil {
		return err
	}
	if title == "" {
		title = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}
	client, err := impexLogin()
	if err != nil {
		return err
	}

	fmt.Printf("Importing %d rows into %q…\n", len(rows), title)
	progress := func(i, total int, matched bool) {
		mark := "✓"
		if !matched {
			mark = "✗"
		}
		r := rows[i-1]
		label := r.Title
		if r.Artist != "" {
			label = r.Artist + " - " + r.Title
		}
		fmt.Printf("  [%d/%d] %s %s\n", i, total, mark, label)
	}
	res, err := impex.ImportPlaylist(context.Background(), impex.NewClientResolver(client), client, title, rows, progress)

	// Summary (also on failure: the partial result names what went wrong).
	if res != nil {
		fmt.Printf("\nMatched %d/%d rows.\n", len(res.Matched), len(rows))
		if len(res.Unmatched) > 0 {
			fmt.Println("Unmatched:")
			for _, r := range res.Unmatched {
				label := r.Title
				if r.Artist != "" {
					label = r.Artist + " - " + r.Title
				}
				fmt.Println("  - " + label)
			}
		}
	}
	if err != nil {
		return err
	}
	fmt.Printf("Created playlist %q (id %s) with %d tracks.\n", title, res.PlaylistID, len(res.Matched))
	return nil
}
