package engine

import (
	"encoding/json"
	"strings"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/control"
)

// paired are the devices paired with this one, whichever control server runs: until sign-out,
// "Forget paired devices" or the end of the process.
var paired = control.NewSessions()

// PairingHost makes a code that lets one other device control this one, replacing the code
// before, and says all a dialog shows of it in the language of locale (as Text): text is the
// code, what to do with it and the devices paired now; or, while no other device can reach
// this one, how to change that. forget labels the button for ForgetPairedDevices, "" with none
// paired.
func PairingHost(locale string) (text, forget string) {
	mu.Lock()
	srv := ctrlSrv
	mu.Unlock()
	var parts []string
	if srv == nil || config.IsLoopbackAddr(srv.Addr()) {
		parts = append(parts, Text("pairOff", locale))
	} else if code := srv.DeviceCode(); code == "" {
		parts = append(parts, Text("pairNoCode", locale))
	} else {
		parts = append(parts, code, Text("pairHost", locale))
	}
	var names []string
	for _, d := range paired.List() {
		names = append(names, d.Name)
	}
	if len(names) > 0 {
		parts = append(parts, Text("pairList", locale)+" "+strings.Join(names, ", "))
		forget = Text("pairForget", locale)
	}
	return strings.Join(parts, "\n\n"), forget
}

// PairingHostJSON is PairingHost as {"text","forget"}.
func PairingHostJSON(locale string) string {
	text, forget := PairingHost(locale)
	b, _ := json.Marshal(map[string]string{"text": text, "forget": forget})
	return string(b)
}

// ForgetPairedDevices ends every pairing with this device, the web remote's too.
func ForgetPairedDevices() { paired.Clear() }
