package engine

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
)

// The profile chosen for a sign-in is set on its next client, under a key that is not the
// ARL; one that can no longer be entered is forgotten and the login goes on as the
// account's own profile.
func TestFamilyProfileKeptPerSignIn(t *testing.T) {
	config.SetBaseDir(t.TempDir())
	t.Cleanup(func() { config.SetBaseDir("") })
	const arl = "secret-arl-value"
	key := signInKey(arl)
	if strings.Contains(key, arl) || key == signInKey("another-arl") {
		t.Fatalf("key %q names the ARL or is not per sign-in", key)
	}
	if err := config.SaveFamilyProfile(key, "2"); err != nil {
		t.Fatal(err)
	}
	c := deezer.New(arl)
	chooseProfile(c, arl)
	if c.ProfileID() != "2" {
		t.Fatalf("ProfileID = %q, want the kept 2", c.ProfileID())
	}
	other := deezer.New("another-arl")
	chooseProfile(other, "another-arl")
	if other.ProfileID() != "" {
		t.Fatalf("another sign-in got %q", other.ProfileID())
	}
	if err := profileLoginErr(arl, fmt.Errorf("%w: gone", deezer.ErrProfileUnavailable)); err != nil {
		t.Fatalf("an unavailable profile failed the login: %v", err)
	}
	if got := config.LoadFamilyProfile(key); got != "" {
		t.Fatalf("unavailable profile still kept: %q", got)
	}
	if err := profileLoginErr(arl, deezer.ErrARLExpired); err == nil {
		t.Fatal("another login error was swallowed")
	}
}
