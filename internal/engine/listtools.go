package engine

// Tools over lists the apps share: import a playlist from a CSV, clean a playlist up, export
// the listening history, and the QR code of a link.

import (
	"bytes"
	"context"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/bridge"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/impex"
)

// ImportReport is what ImportPlaylistCSV made: the new playlist, how many rows matched and
// the rows it found nothing for ("Artist - Title").
type ImportReport struct {
	PlaylistID string   `json:"playlistId"`
	Matched    int      `json:"matched"`
	Unmatched  []string `json:"unmatched"`
	Line       string   `json:"line"` // "Imported 12 tracks; 2 not found", in the engine's language
}

// enginePlaylists creates playlists through CreatePlaylist, so the new one shows at once.
type enginePlaylists struct{}

func (enginePlaylists) CreatePlaylist(title string, ids []string) (string, error) {
	return CreatePlaylist(title, ids)
}

// ImportPlaylistCSV creates playlist title from a CSV export (Exportify, another service, a
// spreadsheet): rows are matched by Deezer id, ISRC, then artist and title.
func ImportPlaylistCSV(data, title string) (ImportReport, error) {
	c, err := Online()
	if err != nil {
		return ImportReport{}, err
	}
	rows, err := impex.ParseCSV(strings.NewReader(data))
	if err != nil {
		return ImportReport{}, err
	}
	res, err := impex.ImportPlaylist(context.Background(), impex.NewClientResolver(c), enginePlaylists{}, title, rows, nil)
	rep := ImportReport{Unmatched: []string{}}
	if res != nil {
		rep.PlaylistID, rep.Matched = res.PlaylistID, len(res.Matched)
		for _, r := range res.Unmatched {
			rep.Unmatched = append(rep.Unmatched, strings.Trim(r.Artist+" - "+r.Title, " -"))
		}
	}
	rep.Line = i18n.Tf("Imported %d tracks; %d not found", rep.Matched, len(rep.Unmatched))
	return rep, err
}

// CleanupReport is what PlaylistCleanup found: later copies of a track already listed (same
// title, main artist and length) and tracks Deezer no longer streams.
type CleanupReport struct {
	Duplicates  []bridge.Track `json:"duplicates"`
	Unavailable []bridge.Track `json:"unavailable"`
	// The question before removing both, or "Nothing to clean up" when there is nothing, and
	// the line after, in the engine's language.
	Question string `json:"question,omitempty"`
	Line     string `json:"line"`
	Removed  string `json:"removed,omitempty"`
}

// PlaylistCleanup finds what a playlist could lose; RemoveFromPlaylistAll removes it.
func PlaylistCleanup(id string) (CleanupReport, error) {
	ts, err := PlaylistTracks(id)
	if err != nil {
		return CleanupReport{}, err
	}
	return cleanup(ts), nil
}

func cleanup(ts []deezer.Track) CleanupReport {
	rep := CleanupReport{Duplicates: []bridge.Track{}, Unavailable: []bridge.Track{}}
	seen := map[string]int64{} // title and artist -> a length listed
	for _, t := range ts {
		if t.Unavailable {
			rep.Unavailable = append(rep.Unavailable, bridge.FromTrack(t))
			continue
		}
		key := strings.ToLower(strings.TrimSpace(t.Name)) + "\x00" + mainArtistKey(t)
		if d, ok := seen[key]; ok && absMS(d-t.DurationMS) <= sameLengthMS {
			rep.Duplicates = append(rep.Duplicates, bridge.FromTrack(t))
			continue
		}
		seen[key] = t.DurationMS
	}
	if n := len(rep.Duplicates) + len(rep.Unavailable); n > 0 {
		rep.Question = i18n.Tf("Remove %d copies and %d unavailable tracks?", len(rep.Duplicates), len(rep.Unavailable))
		rep.Removed = i18n.Tf("Removed %d tracks", n)
	} else {
		rep.Line = i18n.T("Nothing to clean up")
	}
	return rep
}

// sameLengthMS is how far apart two copies of a track may be in length.
const sameLengthMS = 2000

func mainArtistKey(t deezer.Track) string {
	if len(t.Artists) == 0 {
		return ""
	}
	if t.Artists[0].ID != "" {
		return t.Artists[0].ID
	}
	return strings.ToLower(t.Artists[0].Name)
}

func absMS(d int64) int64 {
	if d < 0 {
		return -d
	}
	return d
}

// RemoveFromPlaylistAll removes the tracks ids from a playlist the account owns, stopping at the
// first failure.
func RemoveFromPlaylistAll(playlistID string, ids []string) error {
	for _, id := range ids {
		if err := RemoveFromPlaylist(playlistID, id); err != nil {
			return err
		}
	}
	return nil
}

// HistoryCSV is the whole local listening history, newest first, as CSV.
func HistoryCSV() (string, error) {
	st := historyStore()
	if st == nil {
		return "", errors.New("history unavailable")
	}
	entries, err := st.Recent(0)
	if err != nil {
		return "", err
	}
	var b bytes.Buffer
	w := csv.NewWriter(&b)
	_ = w.Write([]string{"Played at", "Title", "Artist", "Album", "Seconds played", "Length (s)", "Deezer id"})
	for _, e := range entries {
		_ = w.Write([]string{
			time.Unix(e.StartedAt, 0).UTC().Format(time.RFC3339), e.Title, e.Artist, e.Album,
			strconv.FormatInt(e.DurationPlayedSec, 10), strconv.FormatInt(e.DurationMS/1000, 10), e.TrackID,
		})
	}
	w.Flush()
	return b.String(), w.Error()
}

// ExportHistory writes HistoryCSV to the download folder as purpledisc-history-<date>.csv and
// returns where: the hosts without a save dialog of their own (the terminal app, Win32).
func ExportHistory() (string, error) {
	data, err := HistoryCSV()
	if err != nil {
		return "", err
	}
	dir := DownloadDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	path := filepath.Join(dir, "purpledisc-history-"+time.Now().Format("2006-01-02")+".csv")
	return path, os.WriteFile(path, []byte(data), 0o644)
}

// SizeText is n bytes as the apps show a download's size: "840 KB", "12.3 MB", "1.2 GB", in the
// decimal mark of the engine's language.
func SizeText(n int64) string {
	switch {
	case n >= 1_000_000_000:
		return oneDecimal(float64(n)/1e9) + " GB"
	case n >= 1_000_000:
		return oneDecimal(float64(n)/1e6) + " MB"
	}
	return strconv.FormatInt((n+999)/1000, 10) + " KB"
}

// QRPNG is the QR code of text as a size×size PNG, nil when text does not fit one.
func QRPNG(text string, size int) []byte {
	b, err := qrcode.Encode(text, qrcode.Medium, size)
	if err != nil {
		return nil
	}
	return b
}
