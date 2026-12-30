// Package pictures keeps fetched cover art in the cache folder's "pictures" directory,
// shared by every app: a CDN picture never changes under its URL (which names its
// hash), so one fetched once comes back at once afterwards, also offline. The directory
// keeps the most recently used maxSize bytes.
package pictures

import (
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
)

// maxSize bounds the cache; past it, the least recently used pictures go until it holds
// three quarters of that.
const maxSize = 64 << 20

var cache struct {
	sync.Mutex
	counted bool
	size    int64
	keeps   int // pictures kept by this app since start
}

// remeasureEvery keeps the folder is measured again (other apps add to it too).
const remeasureEvery = 50

// path is where url's picture is kept, "" without a cache folder.
func path(url string) string {
	base, err := config.CacheBaseDir()
	if err != nil || base == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(url))
	return filepath.Join(base, "pictures", hex.EncodeToString(sum[:20]))
}

// Load returns url's picture when it is kept, marking it as recently used: its time moves
// when it is over an hour old, not on every show (the pruning's order needs no finer).
func Load(url string) ([]byte, bool) {
	p := path(url)
	if p == "" {
		return nil, false
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	fi, err := f.Stat()
	if err != nil {
		return nil, false
	}
	b := make([]byte, fi.Size())
	if _, err := io.ReadFull(f, b); err != nil {
		return nil, false
	}
	if now := time.Now(); now.Sub(fi.ModTime()) > time.Hour {
		_ = os.Chtimes(p, now, now)
	}
	return b, true
}

// Keep stores url's picture (written whole, then renamed) and prunes the cache. A
// picture that cannot be kept is only fetched again next time.
func Keep(url string, b []byte) {
	p := path(url)
	if p == "" {
		return
	}
	dir := filepath.Dir(p)
	if os.MkdirAll(dir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(dir, "*.part")
	if err != nil {
		return
	}
	_, werr := tmp.Write(b)
	cerr := tmp.Close()
	cache.Lock()
	defer cache.Unlock()
	// What the target held before (a second fetch of one cover): the size grows by the
	// difference. Read and replaced under the lock, so two keeps of one cover count it once.
	var held int64
	if fi, err := os.Stat(p); err == nil {
		held = fi.Size()
	}
	if werr != nil || cerr != nil || os.Rename(tmp.Name(), p) != nil {
		_ = os.Remove(tmp.Name())
		return
	}
	// Other apps write to the folder too: it is measured again every remeasureEvery keeps,
	// so their pictures count before the folder grows far past the limit.
	cache.keeps++
	if !cache.counted || cache.keeps%remeasureEvery == 0 {
		cache.counted, cache.size = true, prune(dir, maxSize)
	} else {
		cache.size += int64(len(b)) - held
	}
	if cache.size > maxSize {
		cache.size = prune(dir, maxSize*3/4)
	}
}

// prune removes the least recently used pictures in dir until at most keep bytes
// remain, and returns what remains.
func prune(dir string, keep int64) int64 {
	entries, _ := os.ReadDir(dir)
	files := make([]os.FileInfo, 0, len(entries))
	var size int64
	for _, e := range entries {
		if fi, err := e.Info(); err == nil && !fi.IsDir() {
			files = append(files, fi)
			size += fi.Size()
		}
	}
	slices.SortFunc(files, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, fi := range files {
		if size <= keep {
			break
		}
		if os.Remove(filepath.Join(dir, fi.Name())) == nil {
			size -= fi.Size()
		}
	}
	return size
}
