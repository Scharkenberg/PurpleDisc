package ui

import (
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/update"

	tea "charm.land/bubbletea/v2"
)

// updateCheckMsg carries a GitHub release check result (internal/update). A failed
// check (err) counts as "no update" and is shown only for a manual re-check.
type updateCheckMsg struct {
	info update.Info
	err  error
}

// updateCheckCmd asks GitHub for the latest release. It's fired once from
// Init (background, non-blocking) and again on a manual re-check from the
// About screen; it never downloads or installs anything.
func (m *Model) updateCheckCmd() tea.Cmd {
	return func() tea.Msg {
		info, err := update.Check(Version)
		return updateCheckMsg{info: info, err: err}
	}
}

// installStartedMsg ends installUpdateCmd: the installer runs (err nil) or a step failed.
type installStartedMsg struct{ err error }

// installUpdateCmd downloads the release's Windows installer into the temp folder, checked
// against its SHA-256, and starts it. The installer asks which apps to install and then
// quits this one through the "PurpleDisc.Quit" event (cmd/purpledisc).
func (m *Model) installUpdateCmd() tea.Cmd {
	info := m.updateInfo
	return func() tea.Msg {
		path := filepath.Join(os.TempDir(), filepath.Base("PurpleDisc-"+info.Latest+"-windows-x64.exe"))
		err := update.Download(info.Installer, info.InstallerSHA256, path)
		if err == nil {
			err = exec.Command(path, "-y").Start()
		}
		return installStartedMsg{err}
	}
}

// openInBrowser opens an http or https url with the OS's default handler; any other
// scheme (file:, UNC paths, custom protocols from a reply) is ignored. Errors are
// ignored, so the UI never blocks or fails on it.
func openInBrowser(link string) {
	if !webLink(link) {
		return
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", link)
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", link)
	default: // linux, bsd, etc.
		cmd = exec.Command("xdg-open", link)
	}
	if cmd.Start() == nil {
		go func() { _ = cmd.Wait() }() // reaped: no zombie stays on Linux and macOS
	}
}

// webLink reports whether link is an absolute http or https URL with a host.
func webLink(link string) bool {
	u, err := url.Parse(strings.TrimSpace(link))
	return err == nil && (u.Scheme == "https" || u.Scheme == "http") && u.Host != ""
}
