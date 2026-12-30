package ui

// Purple Disc Connect: the devices of the account on the LAN, and the one playback is
// routed to (the engine's ConnectDevice). While routed, every key that plays, pauses, seeks
// or steps drives that device through the engine, and the footer shows its track.

import (
	"time"

	"charm.land/bubbles/v2/list"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/discovery"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// devicesDiscoveredMsg carries the result of a LAN device scan.
type devicesDiscoveredMsg struct{ peers []discovery.Device }

// connectMsg is the result of routing playback to a device.
type connectMsg struct {
	addr, name string
	ok         bool
	pair       bool // refused: the device takes paired devices only
}

// pairFailedMsg leaves the code prompt open for another try.
type pairFailedMsg struct{}

// discoverCmd scans the LAN for the account's devices.
func discoverCmd() tea.Cmd {
	return func() tea.Msg {
		return devicesDiscoveredMsg{peers: engine.DiscoverDevices(700 * time.Millisecond)}
	}
}

// connectCmd routes playback to the device at addr.
func (m *Model) connectCmd(addr, name string) tea.Cmd {
	return func() tea.Msg {
		ok := engine.ConnectDevice(addr)
		return connectMsg{addr: addr, name: name, ok: ok, pair: !ok && engine.ConnectNeedsPairing()}
	}
}

// pairCmd sends the code typed to the device and, once paired, connects to it.
func (m *Model) pairCmd(addr, name, code string) tea.Cmd {
	connect := m.connectCmd(addr, name)
	return func() tea.Msg {
		if !engine.PairDevice(addr, code) {
			return pairFailedMsg{}
		}
		return connect()
	}
}

// connected reports the result; the address typed is kept for the next time.
func (m *Model) connected(msg connectMsg) (tea.Model, tea.Cmd) {
	m.loading = false
	if msg.pair { // ask for the code the device shows, on the address entry's screen
		m.pairAddr, m.pairName = msg.addr, msg.name
		m.search.SetValue("")
		m.search.Focus()
		m.screen = screenRemoteInput
		m.status = ""
		return m, nil
	}
	if !msg.ok {
		m.status = i18n.Tf("Couldn't connect to %s", msg.name)
		return m, nil
	}
	m.pairAddr, m.pairName = "", ""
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
		m.status = i18n.T("No devices found. Start the other one with PURPLEDISC_CONTROL=:7654.")
	} else {
		m.status = ""
	}
	return m, nil
}

// remoteEntryView is the address entry.
func (m *Model) remoteEntryView(rows int) string {
	if m.pairAddr != "" {
		return padTo([]string{
			" " + accent.Render(m.pairName),
			" " + engine.Text("pairAsk", ""),
			"   " + m.search.View(),
		}, rows)
	}
	lines := []string{
		" " + i18n.T("Device address (host or host:port):"),
		"   " + m.search.View(),
		"",
		" " + i18n.T("The other device needs its control API on (PURPLEDISC_CONTROL=:7654)"),
		" " + i18n.T("and the same Deezer account or token."),
	}
	return padTo(lines, rows)
}

func boolLabel(b bool) string {
	if b {
		return i18n.T("on")
	}
	return i18n.T("off")
}
