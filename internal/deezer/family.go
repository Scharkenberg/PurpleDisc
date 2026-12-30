package deezer

// Family profiles: the members of a Deezer Family plan this sign-in may enter, and the
// switch of the live session to one of them (user.loginMulti), as deezer.com's
// "Who's listening?" picker does. Adapted from upstream OpenDeezer, fitted to this
// client's staged login.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// ErrProfileUnavailable is returned by Login when the chosen Family profile can no longer be
// entered from this sign-in (a member removed from the plan, another account): the session
// is then the account's own profile and the choice is cleared, so callers may take it as a
// warning.
var ErrProfileUnavailable = errors.New("family profile unavailable")

// Profile is one member of a Deezer Family plan (deezer.getChildAccounts).
type Profile struct {
	UserID  string `json:"userId"`
	Name    string `json:"name"`
	Picture string `json:"picture"` // the avatar's URL, "" when the member has none
	IsKid   bool   `json:"isKid"`
	IsAdmin bool   `json:"isAdmin"` // the plan's owner (no PARENT_ID)
	Current bool   `json:"current"` // the profile this session is in
}

// validProfileID reports whether id is a plain numeric Deezer user id, so it can go into a
// gw body as a number.
func validProfileID(id string) bool {
	_, err := strconv.ParseUint(id, 10, 64)
	return err == nil
}

// SetProfileID chooses the Family profile Login enters ("" = the account's own). It does
// not log in; SwitchProfile switches the live session.
func (c *Client) SetProfileID(id string) error {
	id = strings.TrimSpace(id)
	if id != "" && !validProfileID(id) {
		return fmt.Errorf("invalid profile id %q", id)
	}
	c.mu.Lock()
	c.profileID = id
	c.mu.Unlock()
	return nil
}

// ProfileID is the chosen Family profile ("" = the account's own).
func (c *Client) ProfileID() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.profileID
}

// Profiles lists the members of the account's Family plan this session may enter
// (EXTRA_FAMILY.IS_LOGGABLE_AS); an account without a Family plan has none.
func (c *Client) Profiles() ([]Profile, error) {
	body, err := c.gw("deezer.getChildAccounts", "{}")
	if err != nil {
		return nil, err
	}
	var env struct {
		Results []struct {
			UserID      json.Number `json:"USER_ID"`
			BlogName    string      `json:"BLOG_NAME"`
			Picture     string      `json:"USER_PICTURE"`
			IsKid       bool        `json:"IS_KID"`
			ParentID    json.Number `json:"PARENT_ID"`
			ExtraFamily struct {
				IsLoggableAs bool `json:"IS_LOGGABLE_AS"`
			} `json:"EXTRA_FAMILY"`
		} `json:"results"`
	}
	if err := json.Unmarshal(body, &env); err != nil {
		return nil, fmt.Errorf("parse getChildAccounts: %w", err)
	}
	cur := c.uid()
	out := make([]Profile, 0, len(env.Results))
	for _, r := range env.Results {
		id := r.UserID.String()
		if !r.ExtraFamily.IsLoggableAs || !validProfileID(id) {
			continue
		}
		pid := r.ParentID.String()
		out = append(out, Profile{
			UserID:  id,
			Name:    r.BlogName,
			Picture: gwImage("user", r.Picture),
			IsKid:   r.IsKid,
			IsAdmin: pid == "" || pid == "0",
			Current: id == cur,
		})
	}
	return out, nil
}

// SwitchProfile moves the live session to Family profile id ("" = the account's own) and
// keeps the choice for later logins. On failure the previous profile is entered again and
// the error returned.
func (c *Client) SwitchProfile(id string) error {
	prev := c.ProfileID()
	if err := c.SetProfileID(id); err != nil {
		return err
	}
	if err := c.Login(); err != nil {
		_ = c.SetProfileID(prev)
		_ = c.Login()
		return err
	}
	return nil
}

// profileUnavailable commits s, the account's own session, clears the choice when it is
// still want, and returns ErrProfileUnavailable with why.
func (c *Client) profileUnavailable(s sessionData, want, why string) error {
	c.commitSession(s)
	c.mu.Lock()
	if c.profileID == want {
		c.profileID = ""
	}
	c.mu.Unlock()
	return fmt.Errorf("%w: %s", ErrProfileUnavailable, why)
}

// gwWith is one gw call with an explicit token and cookie, for a session not yet committed.
func (c *Client) gwWith(apiToken, cookie, method, jsonBody string) ([]byte, error) {
	u := gwURL + "?method=" + method + "&input=3&api_version=1.0&api_token=" + url.QueryEscape(apiToken) +
		"&cid=" + strconv.Itoa(rand.IntN(1e9))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, u, strings.NewReader(jsonBody))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Cookie", cookie)
	req.Header.Set("Content-Type", "application/json")
	webHeaders(req, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, classifyNet(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 != 2 {
		return nil, fmt.Errorf("deezer gw %s: %s", method, resp.Status)
	}
	return readBody(resp.Body)
}
