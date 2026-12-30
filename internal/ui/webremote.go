package ui

// The phone web remote and the control API, as the engine serves them: on and off, the
// pairing code, the URL as a QR block, and the control API's switch and token, applied at once.

import (
	"strings"

	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	"github.com/charmbracelet/x/ansi"
	qrcode "github.com/skip2/go-qrcode"
)

// webRemoteState is what the Web Remote screen shows, read from the engine.
type webRemoteState struct {
	on        bool
	url, code string
	qr        string // the URL as a terminal QR block
	api       bool   // the control API runs
	apiAddr   string
	token     bool // a control token is set
	pairing   bool // other devices must pair

	pairText, pairForget string // the code for another device (engine.PairingHost), while it shows
}

// readWebRemote reads the engine's web remote and control settings; the QR block is made
// again only when the URL changes.
func (m *Model) readWebRemote() {
	w := &m.webRemote
	info := engine.WebRemoteInfo()
	w.on, _ = info["enabled"].(bool)
	w.code, _ = info["code"].(string)
	url, _ := info["url"].(string)
	if url != w.url {
		w.url, w.qr = url, ""
		if q, err := qrcode.New(url, qrcode.Medium); url != "" && err == nil {
			w.qr = q.ToSmallString(false)
		}
	}
	if m.screen != screenWebRemote { // the bar's chip needs the remote only
		return
	}
	cfg := engine.ControlConfig()
	w.api, _ = cfg["running"].(bool)
	w.apiAddr, _ = cfg["addr"].(string)
	tok, _ := cfg["token"].(string)
	w.token = tok != ""
	w.pairing = engine.RequirePairing()
}

// handleWebRemoteKey drives the Web Remote screen: Enter turns the remote on or off, a the
// control API, t sets its token, p whether other devices must pair, d shows a code for one.
func (m *Model) handleWebRemoteKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	if m.ctrlEditToken {
		switch msg.String() {
		case "esc":
			m.endTokenEdit()
			m.status = ""
			return m, nil
		case "enter":
			tok := strings.TrimSpace(m.search.Value())
			m.endTokenEdit()
			cfg := engine.ControlConfig()
			on, _ := cfg["enabled"].(bool)
			addr, _ := cfg["addr"].(string)
			engine.SetControlConfig(on, addr, tok)
			m.readWebRemote()
			if tok == "" {
				m.status = i18n.T("Token cleared")
			} else {
				m.status = i18n.T("Token saved")
			}
			return m, nil
		}
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	if m.webRemote.pairText != "" {
		switch msg.String() {
		case "x":
			if m.webRemote.pairForget != "" {
				engine.ForgetPairedDevices()
				m.webRemote.pairText = ""
			}
		case "esc", "backspace", "enter":
			m.webRemote.pairText = ""
		case "q":
			return m, tea.Quit
		}
		return m, nil
	}

	switch msg.String() {
	case "d":
		m.webRemote.pairText, m.webRemote.pairForget = engine.PairingHost("")
		return m, nil
	case "a":
		cfg := engine.ControlConfig()
		on, _ := cfg["enabled"].(bool)
		addr, _ := cfg["addr"].(string)
		tok, _ := cfg["token"].(string)
		engine.SetControlConfig(!on, addr, tok)
		m.readWebRemote()
		if m.webRemote.api {
			m.status = i18n.Tf("Control API on (%s)", m.webRemote.apiAddr)
		} else {
			m.status = i18n.T("Control API off")
		}
		return m, nil
	case "t":
		tok, _ := engine.ControlConfig()["token"].(string)
		m.search.CharLimit = 0 // tokens can be longer than a search
		m.search.SetValue(tok)
		m.search.EchoMode = textinput.EchoPassword
		m.search.Focus()
		m.ctrlEditToken = true
		m.status = ""
		return m, nil
	case "p":
		if !engine.SetRequirePairing(!m.webRemote.pairing) {
			return m, nil
		}
		m.readWebRemote()
		if m.webRemote.pairing {
			m.status = i18n.T("Other devices now need the code or the token")
		} else {
			m.status = i18n.T("Other devices of your account connect without a code")
		}
		return m, nil
	case "esc", "backspace":
		m.showMenu()
		m.status = ""
		return m, nil
	case "q":
		return m, tea.Quit
	case "enter", "space":
		on := !m.webRemote.on
		if on {
			m.status = i18n.T("Starting web remote…")
		} else {
			m.status = i18n.T("Web remote disabled")
		}
		return m, func() tea.Msg {
			engine.WebRemoteSetEnabled(on)
			return webRemoteDoneMsg{}
		}
	}
	return m, nil
}

// webRemoteDoneMsg follows a change of the web remote.
type webRemoteDoneMsg struct{}

// endTokenEdit returns the shared text input to its search settings.
func (m *Model) endTokenEdit() {
	m.ctrlEditToken = false
	m.search.Blur()
	m.search.EchoMode = textinput.EchoNormal
	m.search.CharLimit = searchCharLimit
}

// webRemoteView renders the Web Remote screen.
func (m *Model) webRemoteView(rows, width int) string {
	w := m.webRemote
	var lines []string
	if w.pairText != "" {
		lines = append(lines, " "+accent.Render(engine.Text("pairDevice", "")), "")
		for _, l := range strings.Split(ansi.Wordwrap(w.pairText, max(width-2, 10), ""), "\n") {
			lines = append(lines, " "+l)
		}
		if w.pairForget != "" {
			lines = append(lines, "", " x  "+w.pairForget)
		}
		return padTo(lines, rows)
	}
	if !w.on {
		lines = append(lines, " "+i18n.T("Web remote is off."), "")
	} else {
		lines = append(lines, " "+i18n.T("Scan with your phone (same Wi-Fi), then enter the code."), "")
		lines = append(lines, pairs([][2]string{
			{i18n.T("Code"), accent.Render(w.code)},
			{"URL", w.url},
		})...)
		lines = append(lines, "")
		if w.qr != "" {
			lines = append(lines, centered(width, strings.Split(strings.TrimRight(w.qr, "\n"), "\n")...)...)
			lines = append(lines, "")
		}
	}

	// Control API: the remote-control feature and MCP, beside the pairing above.
	apiStatus := i18n.T("off")
	if w.api {
		apiStatus = i18n.T("on") + " · " + w.apiAddr
	}
	tokenStatus := i18n.T("not set")
	if w.token {
		tokenStatus = i18n.T("set")
	}
	if m.ctrlEditToken {
		tokenStatus = m.search.View()
	}
	lines = append(lines, " "+accent.Render(i18n.T("Control API")))
	lines = append(lines, pairs([][2]string{
		{i18n.T("Status"), apiStatus}, {i18n.T("Token"), tokenStatus},
		{i18n.T("Require pairing"), boolLabel(m.webRemote.pairing)},
	})...)
	return padTo(lines, rows)
}
