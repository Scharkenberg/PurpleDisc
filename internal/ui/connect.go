package ui

// Purple Disc Connect: the devices of the account on the LAN, and the one playback is
// routed to (the engine's ConnectDevice). While routed, every key that plays, pauses, seeks
// or steps drives that device through the engine, and the footer shows its track.

import (
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/discovery"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/charmbracelet/bubbles/list"
	tea "github.com/charmbracelet/bubbletea"
)

// devicesDiscoveredMsg carries the result of a LAN device scan.
type devicesDiscoveredMsg struct{ peers []discovery.Device }

// connectMsg is the result of routing playback to a device.
type connectMsg struct {
	addr, name string
	ok         bool
}

// discoverCmd scans the LAN for the account's devices.
func discoverCmd() tea.Cmd {
	return func() tea.Msg {
		return devicesDiscoveredMsg{peers: engine.DiscoverDevices(700 * time.Millisecond)}
	}
}

// connectCmd routes playback to the device at addr.
func (m *Model) connectCmd(addr, name string) tea.Cmd {
	return func() tea.Msg {
		return connectMsg{addr: addr, name: name, ok: engine.ConnectDevice(addr)}
	}
}

// connected reports the result; the address typed is kept for the next time.
func (m *Model) connected(msg connectMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if !msg.ok {
		m.status = i18n.Tf("Couldn't connect to %s", msg.name)
		return m, nil
	}
	_ = SaveLastPeer(msg.addr)
	m.status = i18n.Tf("Playing on %s", msg.name)
	m.showMenu()
	return m, nil
}

// showDevices lists the devices found: a row to disconnect while routed, the address entry,
// then each device.
func (m *Model) showDevices(msg devicesDiscoveredMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	var items []list.Item
	if dev := m.ev.device; dev != "" {
		items = append(items, row{kind: rowMenu, action: actDisconnect,
			title: i18n.T("Play on this device"), desc: i18n.Tf("now on %s", dev)})
	}
	items = append(items, row{
		kind: rowMenu, action: actRemoteManual,
		title: i18n.T("Enter address…"), desc: i18n.T("type a host:port manually"),
	})
	for _, p := range msg.peers {
		items = append(items, peerRow(p))
	}
	m.setList(i18n.T("Connect to a device"), items)
	m.screen = screenRemote
	if len(msg.peers) == 0 {
		m.status = i18n.T("No devices found — enable PURPLEDISC_CONTROL=:7654 on the target.")
	} else {
		m.status = ""
	}
	return m, nil
}

// remoteEntryView is the address entry.
func (m *Model) remoteEntryView(rows int) string {
	lines := []string{
		" " + i18n.T("Peer address (host or host:port, default port 7654):"),
		"   " + m.search.View(),
		"",
		" " + i18n.T("The peer must have its control API enabled (PURPLEDISC_CONTROL=:7654),"),
		" " + i18n.T("and be on the same Deezer account (or share a token)."),
	}
	return padTo(lines, rows)
}

func boolLabel(b bool) string {
	if b {
		return i18n.T("on")
	}
	return i18n.T("off")
}
