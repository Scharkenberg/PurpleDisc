package engine

// Family profiles: the members of the signed-in account's Family plan, and a switch of the
// session to one of them, kept per sign-in for the next start. A switch is a sign-out and a
// sign-in as that member, so the queue, likes, history and caches follow the member as they
// follow another account.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"sync"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

var (
	signInMu  sync.Mutex
	signInARL string // the ARL of the current sign-in, for a profile switch (never written)
)

// signInKey names a sign-in in family.json without its secret.
func signInKey(arl string) string {
	h := sha256.Sum256([]byte("purpledisc-family:" + arl))
	return hex.EncodeToString(h[:8])
}

// chooseProfile sets the profile kept for arl on c before its login.
func chooseProfile(c *deezer.Client, arl string) {
	if id := config.LoadFamilyProfile(signInKey(arl)); id != "" {
		if err := c.SetProfileID(id); err != nil {
			_ = config.SaveFamilyProfile(signInKey(arl), "")
		}
	}
}

// profileLoginErr takes a login's error: a kept profile that can no longer be entered is
// forgotten and the account's own profile used (the client already committed it).
func profileLoginErr(arl string, err error) error {
	if errors.Is(err, deezer.ErrProfileUnavailable) {
		pdlog.Warn("family profile: %v; the account's own profile is used", err)
		_ = config.SaveFamilyProfile(signInKey(arl), "")
		return nil
	}
	return err
}

// ProfilesJSON lists the Family plan's members this sign-in may enter, as
// [{"userId","name","picture","isKid","isAdmin","current"}]; "[]" without a Family plan or
// signed out.
func ProfilesJSON() string {
	ps := Profiles()
	if ps == nil {
		return "[]"
	}
	b, _ := json.Marshal(ps)
	return string(b)
}

// Profiles is ProfilesJSON's list; nil without a Family plan of two members or more.
func Profiles() []deezer.Profile {
	c := Client()
	if c == nil || OfflineMode() {
		return nil
	}
	ps, err := c.Profiles()
	if err != nil || len(ps) < 2 {
		if err != nil {
			pdlog.Debug("family profiles: %v", err)
		}
		return nil
	}
	return ps
}

// SwitchProfile signs in again as the Family profile id ("" = the account's own) and keeps
// the choice for the next start. False when the switch failed; the session is then the
// one before it, signed in again.
func SwitchProfile(id string) bool {
	signInMu.Lock()
	arl := signInARL
	signInMu.Unlock()
	if arl == "" {
		return false
	}
	key := signInKey(arl)
	prev := config.LoadFamilyProfile(key)
	if err := config.SaveFamilyProfile(key, id); err != nil {
		return false
	}
	signOut(true)
	if Init(arl) && (id == "" || Client() != nil && Client().UserID() == id) {
		return true
	}
	_ = config.SaveFamilyProfile(key, prev)
	signOut(true)
	Init(arl)
	return false
}
