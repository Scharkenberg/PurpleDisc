package config

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestTightenPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("no such modes")
	}
	tmp := t.TempDir()
	t.Setenv("HOME", tmp)
	dir, target := filepath.Join(tmp, "config"), filepath.Join(tmp, "elsewhere")
	for _, d := range []string{dir, target} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	link := filepath.Join(tmp, "cache")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	SetBaseDir(dir)
	SetCacheBaseDir(link)
	t.Cleanup(func() { SetBaseDir(""); SetCacheBaseDir("") })
	TightenPermissions()
	for d, want := range map[string]os.FileMode{dir: 0o700, target: 0o755} { // a link's target is not ours
		if fi, err := os.Stat(d); err != nil || fi.Mode().Perm() != want {
			t.Errorf("%s: %v, %v; want %o", filepath.Base(d), fi.Mode().Perm(), err, want)
		}
	}
}
