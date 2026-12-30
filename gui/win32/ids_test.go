//go:build windows

package main

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/audio"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/engine"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
)

// Every command id, with every base + index range expanded, is one command's: a menu item
// never runs another (Show web remote address once set a sleep timer).
func TestCommandIDsAreDisjoint(t *testing.T) {
	ranges := map[string]int{
		"idQuality": 3, "idRepeat": 3, "idCrossfade": len(fades), "idSpeed": len(speeds),
		"idPreset": len(audio.EQPresetNames), "idSleep": len(presets), "idAfterSearch": len(afterModes),
		"idSort": len(engine.ListSorts), "idStats": len(statsPeriods), "idSmart": len(engine.SmartDownloadCounts),
		"idScrobble": 2, "idExplicit": 8, "idReport": len(engine.TrackProblems("")),
		"idMoreKind": len(moreKinds), "idMoreLang": 1 + len(i18n.Available()), "idMoreDevice": 30,
		"idMoreCacheSize": len(cacheSizes), "idMoreCacheAge": len(cacheAges),
		"idMoreEQ": len(audio.EQBands()) * len(eqSteps), "idMorePreamp": len(eqSteps), "idMoreTheme": len(themes),
	}
	seen := map[int64]string{}
	fset := token.NewFileSet()
	entries, _ := os.ReadDir(".")
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			g, ok := d.(*ast.GenDecl)
			if !ok || g.Tok != token.CONST {
				continue
			}
			for _, s := range g.Specs {
				vs := s.(*ast.ValueSpec)
				for i, name := range vs.Names {
					if !strings.HasPrefix(name.Name, "id") || i >= len(vs.Values) {
						continue
					}
					lit, ok := vs.Values[i].(*ast.BasicLit)
					if !ok || lit.Kind != token.INT {
						continue
					}
					v, _ := strconv.ParseInt(lit.Value, 0, 64)
					n := max(1, ranges[name.Name])
					for k := range int64(n) {
						if other, dup := seen[v+k]; dup {
							t.Errorf("command id %d is %s and %s+%d", v+k, other, name.Name, k)
						}
						seen[v+k] = name.Name
					}
				}
			}
		}
	}
	if len(seen) < 50 {
		t.Fatalf("found %d ids: the parse missed the consts", len(seen))
	}
}
