package ui

// A whole album or playlist row queued (e, E) or added to a playlist (a): the engine's
// QueueCollection and AddCollectionToPlaylist.

import (
	tea "charm.land/bubbletea/v2"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// isCollection reports whether r is an album or a playlist row.
func isCollection(r row) bool { return r.kind == rowAlbum || r.kind == rowPlaylist }

// collectionOf is an album or playlist row's kind and id.
func collectionOf(r row) (kind, id string) {
	if r.kind == rowAlbum {
		return "album", r.album.ID
	}
	return "playlist", r.playlist.ID
}

// queueCollectionCmd queues r's tracks after the playing one (next) or at the end; with
// nothing queued they play.
func (m *Model) queueCollectionCmd(r row, next bool) tea.Cmd {
	kind, id := collectionOf(r)
	return func() tea.Msg {
		n, err := engine.QueueCollection(kind, id, next)
		switch {
		case err != nil:
			return errMsg{err}
		case n == 0:
			return statusMsg{text: i18n.T("No playable tracks.")}
		case next:
			return statusMsg{text: i18n.Tf("Playing next: %s", r.title)}
		}
		return statusMsg{text: i18n.Tf("Added to queue: %s", r.title)}
	}
}

// addCollectionCmd adds r's playable tracks to p in one request.
func (m *Model) addCollectionCmd(p deezer.Playlist, r row) tea.Cmd {
	kind, id := collectionOf(r)
	return func() tea.Msg {
		if _, err := engine.AddCollectionToPlaylist(kind, id, p.ID); err != nil {
			return playlistOpMsg{err: err}
		}
		return playlistOpMsg{status: i18n.Tf("Added to %s", p.Name)}
	}
}

// createWithCollectionCmd creates a playlist holding r's playable tracks.
func (m *Model) createWithCollectionCmd(title string, r row) tea.Cmd {
	kind, id := collectionOf(r)
	return playlistOpCmd(func() error {
		ts, err := engine.CollectionTracks(kind, id)
		if err != nil {
			return err
		}
		var ids []string
		for _, t := range ts {
			if !t.Unavailable {
				ids = append(ids, t.ID)
			}
		}
		_, err = engine.CreatePlaylist(title, ids)
		return err
	}, i18n.Tf("Created playlist %s", title), true)
}

// copyLink puts the highlighted row's deezer.com link (else the playing item's) on the
// clipboard through the terminal (OSC 52), with one status line.
func (m *Model) copyLink() tea.Cmd {
	kind, id := "", ""
	if it, ok := m.list.SelectedItem().(row); ok && m.screen == screenList {
		kind, id = m.item(it)
	}
	if id == "" && m.ev.npOK {
		kind, id = engine.NowKind(), m.ev.np.ID
	}
	if id == "" {
		return nil
	}
	m.status = i18n.T("Link copied.")
	// OSC 52 through the renderer, never written to the terminal beside a frame.
	return tea.SetClipboard(engine.ItemShareURL(kind, id))
}
