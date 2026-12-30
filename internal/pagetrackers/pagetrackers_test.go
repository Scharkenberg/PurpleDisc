package pagetrackers

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestBlocked(t *testing.T) {
	cases := []struct {
		url       string
		mainFrame bool
		want      bool
	}{
		{"https://www.googletagmanager.com/gtm.js?id=1", false, true},
		{"https://cdn.segment.com/analytics.js", false, true},
		{"https://googletagmanager.com./x", false, true},
		{"https://www.googletagmanager.com/gtm.js", true, false}, // a navigation is never stopped
		{"https://accounts.google.com/o/oauth2/auth", false, false},
		{"https://www.gstatic.com/x.js", false, false},
		{"https://connect.facebook.net/en_US/sdk.js", false, false},
		{"https://connect.facebook.net/en_US/fbevents.js", false, true},
		{"https://connect.facebook.net/signals/config/1", false, true},
		{"https://www.facebook.com/tr?id=1", false, true},
		{"https://www.facebook.com/tr/", false, true},
		{"https://www.facebook.com/x/oauth/status", false, false},
		{"https://www.facebook.com/trending", false, false},
		{"https://appleid.apple.com/auth", false, false},
		{"https://account.deezer.com/login", false, false},
		{"https://notgoogletagmanager.com/x", false, false},
		{"data:text/plain,x", false, false},
	}
	for _, c := range cases {
		if got := Blocked(c.url, c.mainFrame); got != c.want {
			t.Errorf("Blocked(%q, %v) = %v", c.url, c.mainFrame, got)
		}
	}
}

// The WebKit rules decide as Blocked does for subresources.
func TestContentRulesAgree(t *testing.T) {
	var rules []struct {
		Trigger struct {
			URLFilter    string   `json:"url-filter"`
			ResourceType []string `json:"resource-type"`
		} `json:"trigger"`
	}
	if err := json.Unmarshal([]byte(ContentRules()), &rules); err != nil {
		t.Fatal(err)
	}
	for _, u := range []string{
		"https://www.googletagmanager.com/gtm.js", "https://cdn.segment.com/a.js", "https://googletagmanager.com:443/x",
		"https://connect.facebook.net/en_US/fbevents.js", "https://connect.facebook.net/signals/config/1",
		"https://www.facebook.com/tr?id=1", "https://www.facebook.com/tr/", "https://www.facebook.com/tr",
		"https://accounts.google.com/x", "https://connect.facebook.net/en_US/sdk.js", "https://www.facebook.com/trending",
		"https://www.facebook.com/x/oauth/status", "https://notgoogletagmanager.com/x", "https://account.deezer.com/login",
	} {
		hit := false
		for _, r := range rules {
			if slices.Contains(r.Trigger.ResourceType, "document") {
				t.Fatalf("a rule stops navigations: %s", r.Trigger.URLFilter)
			}
			if regexp.MustCompile(r.Trigger.URLFilter).MatchString(u) {
				hit = true
			}
		}
		if hit != Blocked(u, false) {
			t.Errorf("%s: rules %v, Blocked %v", u, hit, !hit)
		}
	}
}

// The Android app keeps its own copy of the list; both must name the same hosts.
func TestAndroidListMatches(t *testing.T) {
	b, err := os.ReadFile("../../gui/android/app/src/main/java/dev/scharkenberg/purpledisc/ui/PageTrackers.kt")
	if err != nil {
		t.Skip(err)
	}
	m := regexp.MustCompile(`(?s)listOf\((.*?)\n    \)`).FindSubmatch(b)
	if m == nil {
		t.Fatal("no host list in PageTrackers.kt")
	}
	var kt []string
	for _, q := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(m[1], -1) {
		kt = append(kt, string(q[1]))
	}
	if !slices.Equal(kt, Hosts) {
		t.Fatalf("PageTrackers.kt %v\npagetrackers.go %v", kt, Hosts)
	}
}

// Every request Blocked stops is one the URL filters hand over.
func TestURLPatternsCover(t *testing.T) {
	var res []*regexp.Regexp
	for _, p := range URLPatterns() {
		res = append(res, regexp.MustCompile("^"+strings.ReplaceAll(regexp.QuoteMeta(p), `\*`, ".*")+"$"))
	}
	urls := []string{"https://connect.facebook.net/en_US/fbevents.js", "https://www.facebook.com/tr?id=1", "wss://api.segment.io/v1"}
	for _, h := range Hosts {
		urls = append(urls, "https://"+h+"/x.js", "https://cdn."+h+"/x.js")
	}
	for _, u := range urls {
		if !Blocked(u, false) {
			t.Fatalf("%s not blocked", u)
		}
		hit := false
		for _, re := range res {
			hit = hit || re.MatchString(u)
		}
		if !hit {
			t.Errorf("%s: no filter hands it over", u)
		}
	}
}
