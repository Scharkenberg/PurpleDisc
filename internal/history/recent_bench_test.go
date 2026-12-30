package history

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The first Recent of a start, on a full file and on that of a listener with few plays.
func BenchmarkFirstRecent(b *testing.B) {
	for _, n := range []int{50, 50000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			path := filepath.Join(b.TempDir(), "1.jsonl")
			var sb strings.Builder
			for i := range n {
				fmt.Fprintf(&sb, `{"trackId":"%d","title":"A song title","artist":"An artist","album":"An album","startedAt":%d,"durationPlayedSec":200,"cover":"0123456789abcdef0123456789abcdef","cdn":"x"}`+"\n", i, i+1)
			}
			if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := New(path).Recent(50); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
