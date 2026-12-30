// Package pagetrackers keeps Deezer's own pages in the apps (the sign-in page, the recap and the
// other embedded pages) from reaching advertising, analytics, A/B testing and survey services.
//
// A request is judged by what it is, not only by its host, so that no sign-in breaks: a page the
// user goes to (a main-frame navigation) is never stopped, and of Facebook only the pixel
// (fbevents.js, its signals config) and its measurement endpoint (/tr) are, not the login SDK or
// the sign-in pages. The hosts listed are ones no provider's sign-in (email, Google, Apple,
// Facebook) uses. The Android app has the same list in PageTrackers.kt; a test keeps the two equal.
package pagetrackers

import (
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
)

// Hosts are blocked with their subdomains.
var Hosts = []string{
	// Google advertising and analytics (Google's sign-in is accounts.google.com and gstatic)
	"googlesyndication.com", "googletagmanager.com", "googletagservices.com",
	"google-analytics.com", "analytics.google.com", "googleadservices.com", "doubleclick.net",
	// analytics pipelines and in-page surveys
	"segment.com", "segment.io", "segmentapis.com", "survicate.com", "survicate-cdn.com",
	// A/B testing, ad and measurement networks
	"kameleoon.io", "kameleoon.eu", "bat.bing.com", "analytics.tiktok.com", "criteo.com", "criteo.net",
	"adnxs.com", "amazon-adsystem.com", "scorecardresearch.com", "hotjar.com",
}

// Blocked reports whether rawURL, asked for by a page (mainFrame false: not navigated to), is a
// tracker.
func Blocked(rawURL string, mainFrame bool) bool {
	if mainFrame {
		return false
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https" && u.Scheme != "wss" && u.Scheme != "ws") {
		return false
	}
	h := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
	path := u.EscapedPath()
	switch {
	case h == "connect.facebook.net":
		return strings.HasSuffix(path, "/fbevents.js") || strings.Contains(path, "/signals/")
	case h == "facebook.com" || strings.HasSuffix(h, ".facebook.com"):
		return path == "/tr" || strings.HasPrefix(path, "/tr/")
	}
	for _, t := range Hosts {
		if h == t || strings.HasSuffix(h, "."+t) {
			return true
		}
	}
	return false
}

// URLPatterns are the requests worth asking Blocked about, as wildcard URL filters (WebView2's
// request filters): every listed host with its subdomains, Facebook's script host and its /tr
// endpoint. A web view that filters with them hears of no other request.
func URLPatterns() []string {
	p := []string{"*://connect.facebook.net/*", "*://facebook.com/tr*", "*://*.facebook.com/tr*"}
	for _, h := range Hosts {
		p = append(p, "*://"+h+"/*", "*://*."+h+"/*")
	}
	return p
}

// subresources are WebKit content blockers' resource types for what a page asks for; "document"
// and "popup" (a navigation) are left out.
var subresources = []string{"image", "style-sheet", "script", "font", "raw", "svg-document", "media", "ping", "fetch", "websocket", "other"}

// ContentRules is the same list as WebKit content-blocker rules (WKContentRuleList on iOS and
// macOS, WebKitUserContentFilter in WebKitGTK). Their regular expressions have no alternation,
// so each case is a rule of its own.
func ContentRules() string {
	type trigger struct {
		URLFilter    string   `json:"url-filter"`
		ResourceType []string `json:"resource-type"`
	}
	type rule struct {
		Trigger trigger           `json:"trigger"`
		Action  map[string]string `json:"action"`
	}
	block := map[string]string{"type": "block"}
	var rules []rule
	add := func(filter string) {
		rules = append(rules, rule{trigger{filter, subresources}, block})
	}
	for _, h := range Hosts {
		add(`^[a-z]+://([^/]+\.)?` + regexp.QuoteMeta(h) + `[:/]`)
	}
	add(`^[a-z]+://connect\.facebook\.net/.*/fbevents\.js`)
	add(`^[a-z]+://connect\.facebook\.net/.*signals/`)
	add(`^[a-z]+://([^/]+\.)?facebook\.com/tr/`)
	add(`^[a-z]+://([^/]+\.)?facebook\.com/tr\?`)
	add(`^[a-z]+://([^/]+\.)?facebook\.com/tr$`)
	b, _ := json.Marshal(rules)
	return string(b)
}
