package engine

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// The remote-control settings go to the config folder in use, both files written.
func TestSetControlConfigWritesConfigDir(t *testing.T) {
	base := t.TempDir()
	config.SetBaseDir(base)
	t.Cleanup(func() { config.SetBaseDir("") })
	SetControlConfig(false, "", "")
	for _, name := range []string{"control.txt", "control-token.txt"} {
		if _, err := os.Stat(filepath.Join(base, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// Switching the control API off keeps the web remote's server and its pairing, and the
// switch reads what was saved, not that a server runs.
func TestControlSwitchOffKeepsWebRemote(t *testing.T) {
	config.SetBaseDir(t.TempDir())
	t.Cleanup(func() { config.SetBaseDir("") })
	old := lanHost
	lanHost = "127.0.0.1" // loopback only in tests
	t.Cleanup(func() { lanHost = old; WebRemoteSetEnabled(false); SetControlConfig(false, "", "") })
	WebRemoteSetEnabled(true)
	if on, _ := ControlConfig()["enabled"].(bool); on {
		t.Fatal("the web remote's server turned the control switch on")
	}
	SetControlConfig(false, "", "")
	if WebRemoteInfo()["enabled"] != true {
		t.Fatal("switching the control API off ended the web remote")
	}
}
