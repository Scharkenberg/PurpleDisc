package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// lockStale is how old a lock file is when its app is taken to have died holding it.
const lockStale = 10 * time.Second

// LockFile creates p exclusively, waiting while another Purple Disc app holds it, so
// two apps never read, edit and write a shared file at the same time; the returned
// function removes it. A lock older than lockStale is taken as left by an app that died.
func LockFile(p string) (func(), error) {
	deadline := time.Now().Add(2 * lockStale)
	for {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_ = f.Close()
			return func() { _ = os.Remove(p) }, nil
		}
		if !errors.Is(err, fs.ErrExist) && !errors.Is(err, fs.ErrPermission) {
			return nil, err
		}
		if fi, serr := os.Stat(p); serr == nil && time.Since(fi.ModTime()) > lockStale {
			_ = os.Remove(p)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New("another app holds " + filepath.Base(p))
		}
		time.Sleep(5 * time.Millisecond)
	}
}
