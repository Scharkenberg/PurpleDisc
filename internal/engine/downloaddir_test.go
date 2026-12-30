package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// The download folder as typed: "~" and a relative path from the home folder, a file refused
// with its name, a folder not there yet kept.
func TestSetDownloadDir(t *testing.T) {
	config.SetBaseDir(t.TempDir())
	t.Cleanup(func() { config.SetBaseDir(""); _ = config.SaveDownloadDir("") })
	t.Setenv("PURPLEDISC_DOWNLOAD_DIR", "")
	home, err := os.UserHomeDir()
	if err != nil {
		t.Skip("no home folder")
	}
	for in, want := range map[string]string{
		"~":              home,
		"~/Music/PD":     filepath.Join(home, "Music", "PD"),
		"Music/PD":       filepath.Join(home, "Music", "PD"),
		"  ~/x  ":        filepath.Join(home, "x"),
	} {
		if err := SetDownloadDir(in); err != nil {
			t.Fatalf("SetDownloadDir(%q): %v", in, err)
		}
		if got := DownloadDir(); got != want {
			t.Errorf("SetDownloadDir(%q) → %q, want %q", in, got, want)
		}
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "a-file.txt")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := SetDownloadDir(file); err == nil || !strings.Contains(err.Error(), file) {
		t.Fatalf("a file was taken as the folder: %v", err)
	}
	if err := SetDownloadDir(filepath.Join(dir, "new")); err != nil {
		t.Fatalf("a folder not there yet was refused: %v", err)
	}
	if err := SetDownloadDir(""); err != nil || DownloadDir() != config.DefaultDownloadDir() {
		t.Fatalf("empty did not restore the default: %v %q", err, DownloadDir())
	}
}
