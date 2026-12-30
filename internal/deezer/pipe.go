package deezer

// Pipe is Deezer's GraphQL API (pipe.deezer.com), used for lyrics, favorites, search
// history and bans. It takes a short-lived JWT from auth.deezer.com for the session's
// arl, renewed with its refresh token (measured 2026-11-23).

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
)

const (
	authHost = "https://auth.deezer.com"
	pipeURL  = "https://pipe.deezer.com/api"
	// jwtMargin renews a JWT this long before it expires, as the web player's
	// requestDelay does.
	jwtMargin = 15 * time.Second
)

// errPipeAuth is a 401 from Pipe or the auth service.
var errPipeAuth = errors.New("pipe: unauthorized")

// pipe runs a GraphQL operation and decodes its data into out. A token error (a 401, or a
// GraphQL error of type JwtTokenExpired, JwtTokenExpiredError or JwtTokenMissingError, as
// Deezer's app 9.0.29.1 reads them) renews the JWT and sends the request once more.
func (c *Client) pipe(op, query string, vars map[string]any, out any) error {
	return c.pipeDo(op, query, vars, out, false, Language())
}

// pipePartial is pipe for a query whose parts may fail on their own (a page's sections):
// the data that came is decoded and the errors are dropped, unless no data came.
func (c *Client) pipePartial(op, query string, vars map[string]any, out any) error {
	return c.pipeDo(op, query, vars, out, true, Language())
}

// pipeDo sends lang as Accept-Language (none when ""): Pipe's texts follow it.
func (c *Client) pipeDo(op, query string, vars map[string]any, out any, partial bool, lang string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if vars == nil {
		vars = map[string]any{}
	}
	body, _ := json.Marshal(map[string]any{"operationName": op, "query": query, "variables": vars})
	for attempt := 0; ; attempt++ {
		jwt, err := c.pipeJWT(ctx, attempt > 0)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, pipeURL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+jwt)
		if lang != "" {
			req.Header.Set("Accept-Language", lang)
		}
		webHeaders(req, "")
		resp, err := c.http.Do(req)
		if err != nil {
			return classifyNet(err)
		}
		b, err := readBody(resp.Body)
		resp.Body.Close()
		if err != nil {
			return err
		}
		tokenErr, err := decodePipe(op, b, out, partial)
		if tokenErr || resp.StatusCode == http.StatusUnauthorized {
			if attempt == 0 {
				continue
			}
			return errPipeAuth
		}
		if errors.Is(err, errUnreadable) {
			return fmt.Errorf("pipe %s: HTTP %d: unreadable reply", op, resp.StatusCode)
		}
		// A 429 or 5xx with a JSON body and no errors array is a refusal, not empty data.
		var pe *PipeError
		if (resp.StatusCode < 200 || resp.StatusCode > 299) && !errors.As(err, &pe) {
			return fmt.Errorf("pipe %s: HTTP %d", op, resp.StatusCode)
		}
		return err
	}
}

var errUnreadable = errors.New("unreadable reply")

// decodePipe reads a Pipe reply in one pass, its data straight into out (nil: none wanted):
// whether a JWT was refused, and the reply's GraphQL errors as a PipeError (in partial mode only
// when no data came).
func decodePipe(op string, b []byte, out any, partial bool) (tokenErr bool, err error) {
	var r struct {
		Data   any `json:"data"`
		Errors []struct {
			Message    string `json:"message"`
			Extensions struct {
				Type string `json:"type"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	r.Data = out // decoded into where it points; set to nil by a null data
	if out == nil {
		r.Data = new(json.RawMessage)
	}
	jerr := json.Unmarshal(b, &r)
	for _, e := range r.Errors {
		tokenErr = tokenErr || strings.HasPrefix(e.Extensions.Type, "JwtToken")
	}
	switch {
	case tokenErr:
		return true, nil
	case jerr != nil:
		return false, errUnreadable
	case len(r.Errors) > 0 && (!partial || r.Data == nil):
		e := &PipeError{Op: op}
		for _, x := range r.Errors {
			e.Messages = append(e.Messages, x.Message)
		}
		return false, e
	}
	return false, nil
}

// PipeError is Pipe's answer with GraphQL errors: it was reached and refused the query.
type PipeError struct {
	Op       string
	Messages []string
}

func (e *PipeError) Error() string { return "pipe " + e.Op + ": " + strings.Join(e.Messages, "; ") }

// says reports whether one of the messages contains s.
func (e *PipeError) says(s string) bool {
	return slices.ContainsFunc(e.Messages, func(m string) bool { return strings.Contains(m, s) })
}

// pipeJWT returns a JWT valid for at least jwtMargin: the cached one, else one
// renewed with the refresh token, else a new one for the arl. force drops the
// cached one (Pipe refused it).
func (c *Client) pipeJWT(ctx context.Context, force bool) (string, error) {
	c.pipeMu.Lock()
	defer c.pipeMu.Unlock()
	if !force && c.jwt != "" && time.Until(c.jwtExp) > jwtMargin {
		return c.jwt, nil
	}
	var jwt, refresh string
	var err error
	if c.jwtRefresh != "" {
		b, _ := json.Marshal(map[string]string{"refresh_token": c.jwtRefresh})
		jwt, refresh, err = c.authCall(ctx, authHost+"/login/renew?jo=p&rto=p&i=p", b, false)
	}
	if c.jwtRefresh == "" || err != nil {
		jwt, refresh, err = c.authCall(ctx, authHost+"/login/arl?jo=p&rto=p&i=c", nil, true)
	}
	if err != nil {
		return "", err
	}
	// The exp claim; a JWT without one is renewed at the next call.
	c.jwt, c.jwtRefresh, c.jwtExp = jwt, refresh, time.Now()
	if parts := strings.Split(jwt, "."); len(parts) > 1 {
		var claims struct {
			Exp int64 `json:"exp"`
		}
		if b, err := base64.RawURLEncoding.DecodeString(parts[1]); err == nil && json.Unmarshal(b, &claims) == nil && claims.Exp > 0 {
			c.jwtExp = time.Unix(claims.Exp, 0)
		}
	}
	return jwt, nil
}

// authCall asks the auth service for a JWT and a refresh token.
func (c *Client) authCall(ctx context.Context, u string, body []byte, withSession bool) (jwt, refresh string, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if withSession {
		_, cookie := c.session()
		req.Header.Set("Cookie", cookie)
	}
	webHeaders(req, "")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", "", classifyNet(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return "", "", errPipeAuth
	}
	var r struct {
		JWT     string `json:"jwt"`
		Refresh string `json:"refresh_token"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&r); err != nil || r.JWT == "" {
		return "", "", fmt.Errorf("auth: HTTP %d: no token", resp.StatusCode)
	}
	return r.JWT, r.Refresh, nil
}
