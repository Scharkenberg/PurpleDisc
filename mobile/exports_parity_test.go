package pdmobile

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// Calls only one library has, by design: the platform's own (an ARL kept by the app,
// audio devices, a folder chosen on the desktop, gomobile's lifecycle) or a name the other
// spells differently. A new call missing from one side fails the test until it is added
// there or listed here with its reason.
var exportsOnlyIn = map[string]string{
	// desktop: the engine keeps the ARL; mobile keeps it in the Keystore or the Keychain
	"SaveArl": "c", "SavedArl": "c", "ForgetArl": "c",
	// desktop: output devices and exclusive mode (the phone's audio is the system's)
	"AudioDevices": "c", "CurrentAudioDevice": "c", "SetAudioDevice": "c", "Exclusive": "c", "SetExclusive": "c",
	// desktop: the cache folder is chosen by the user; mobile passes the app's own (SetCacheDir)
	"SetMediaCacheDir": "c", "SetCacheDir": "m", "SetDataDir": "m",
	// desktop: a top-tracks list of its own and a download folder (the phones show the
	// artist profile's top tracks and save to the platform's folder)
	"ArtistTop": "c", "SetDownloadDir": "c",
	// C memory and the desktop's web frames
	"Free": "c", "FreeBytes": "c", "WebFrame": "c", "RecapAction": "c",
	// desktop: WebView2's request filters (WebKit and Android match the rules themselves)
	"TrackerFilters": "c",
	// mobile: the phone's own switches and system hooks
	"ConnectHostSetEnabled": "m", "ConnectHostInfo": "m", "ReopenOutput": "m", "SetOutputSuspended": "m",
	"SetTransliterator": "m",
	"SetNetworkMetered": "m", "WebPage": "m", "PeekNotifications": "m",
	"AddressesChanged": "m", // Android's network callback; desktops hear the system themselves
	// the same call under another name
	"Poll": "c", "PollSnapshot": "m",
	"QueueAppend": "c", "AppendQueue": "m", "QueueSet": "c", "SetQueue": "m",
	"QueueSetIndex": "c", "SetQueueIndex": "m",
	"Private": "c", "PrivateSession": "m", "SetPrivate": "c", "SetPrivateSession": "m",
	"ScrobbleSession": "m", "SetScrobbleSession": "m",
	"SleepTimerActive": "c", "SleepActive": "m", "SleepTimerEndOfTrack": "c", "SleepEndOfTrack": "m",
	"SleepTimerRemainingMS": "c", "SleepRemainingMS": "m",
	"SmartDownloads": "c", "SmartDownloadsCount": "m", "SmartDownloadsWifiOnly": "m",
}

// The desktop library (corelib, //export DZ…) and the gomobile one offer the same calls.
func TestExportsMatchCorelib(t *testing.T) {
	norm := func(s string) string { return strings.TrimSuffix(s, "JSON") }
	c := map[string]bool{}
	files, _ := filepath.Glob(filepath.Join("..", "corelib", "*.go"))
	re := regexp.MustCompile(`(?m)^//export DZ(\w+)`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			c[norm(m[1])] = true
		}
	}
	m := map[string]bool{}
	pkgs, err := parser.ParseDir(token.NewFileSet(), ".", func(fi os.FileInfo) bool {
		return !strings.HasSuffix(fi.Name(), "_test.go")
	}, 0)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range pkgs {
		for _, f := range p.Files {
			for _, d := range f.Decls {
				if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.IsExported() {
					m[norm(fd.Name.Name)] = true
				}
			}
		}
	}
	var missing []string
	for n := range c {
		if !m[n] && exportsOnlyIn[n] != "c" {
			missing = append(missing, "mobile lacks "+n)
		}
	}
	for n := range m {
		if !c[n] && exportsOnlyIn[n] != "m" {
			missing = append(missing, "corelib lacks DZ"+n)
		}
	}
	slices.Sort(missing)
	if len(missing) > 0 {
		t.Errorf("export parity:\n%s", strings.Join(missing, "\n"))
	}
}
