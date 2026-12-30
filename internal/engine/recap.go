package engine

// My Deezer Year, Deezer's yearly recap, drawn natively: the story's cards from Pipe become
// slides (recapyear.go). The Library banner can be closed for the year; playback pauses while the
// deck shows and resumes after it if it was playing. Deezer's other web features (the music
// quizzes, the AI playlist) still open as Deezer's pages, framed on the desktops (WebFrame).

import (
	"context"
	"errors"
	"html"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Scharkenberg/PurpleDisc/v4/internal/config"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/deezer"
	"github.com/Scharkenberg/PurpleDisc/v4/internal/i18n"
	pdlog "github.com/Scharkenberg/PurpleDisc/v4/internal/log"
)

// recapFetch lets one request for the year's cards run at a time (recapCards).
var recapFetch sync.Mutex

var recap struct {
	sync.Mutex
	user, lang string             // whose cards, asked in which language
	cards      []deezer.RecapCard // nil: no story
	checked    time.Time
	resume     bool // the deck paused playback
}

// recapRecheck is how long an answer stands; the season opens and closes on Deezer's side.
const recapRecheck = 6 * time.Hour

// RecapWeb is where a story that cannot be read here is opened: deezer.com.
const RecapWeb = "https://www.deezer.com/"

// RecapYear is the year the recap covers: the current one from July, else the last.
func RecapYear() int {
	now := time.Now()
	if now.Month() >= time.July {
		return now.Year()
	}
	return now.Year() - 1
}

// SetLanguage sets the language the engine asks Deezer's texts in (notifications, moods, playlist
// titles, the year's story) and writes its own sentences in; locale as "de" or "en-US". Hosts call
// it at start and when the user picks another language.
func SetLanguage(locale string) {
	i18n.SetLocale(locale)
	deezer.SetLanguage(locale)
}

// recapCards is the year's cards for this account: Deezer's answer (a story, or none) stands
// recapRecheck; a request that got no answer is an error and is asked again on the next call.
func recapCards() ([]deezer.RecapCard, error) {
	c := netClient()
	if c == nil {
		return nil, errNotReady
	}
	uid, lang := UserID(), deezer.Language()
	// One request at a time: the banner, the nav entry and the deck asking at start share the
	// first answer instead of each sending the year's query.
	recapFetch.Lock()
	defer recapFetch.Unlock()
	recap.Lock()
	if recap.user == uid && recap.lang == lang && time.Since(recap.checked) < recapRecheck {
		defer recap.Unlock()
		if recap.cards == nil {
			return nil, deezer.ErrNoRecap
		}
		return recap.cards, nil
	}
	recap.Unlock()
	cards, err := c.YearRecap(lang)
	if err != nil && !errors.Is(err, deezer.ErrNoRecap) {
		pdlog.Warn("my deezer year: %v", err)
		return nil, err
	}
	recap.Lock()
	recap.user, recap.lang, recap.cards, recap.checked = uid, lang, cards, time.Now()
	recap.Unlock()
	return cards, err
}

// RecapYearSlides is the year's story as slides, deezer.ErrNoRecap when the account has none.
func RecapYearSlides() ([]Slide, error) {
	cards, err := recapCards()
	if err != nil {
		return nil, err
	}
	slides := yearSlides(cards)
	if len(slides) == 0 {
		return nil, deezer.ErrNoRecap
	}
	return slides, nil
}

// RecapDeck is the year's reply to a host: its slides and the address to open it elsewhere.
type RecapDeck struct {
	Year   int     `json:"year"`
	Slides []Slide `json:"slides"`
	Web    string  `json:"web"`
}

// RecapYearJSON is RecapDeck as JSON, or {error, kind} ("none" when there is no story).
func RecapYearJSON() []byte {
	slides, err := RecapYearSlides()
	return ReplyJSON(RecapDeck{Year: RecapYear(), Slides: slides, Web: RecapWeb}, err)
}

// RecapAvailable reports whether Deezer has a My Deezer Year story for this account.
func RecapAvailable() bool {
	cards, err := recapCards()
	return err == nil && len(cards) > 0
}

func recapKey() string { return UserID() + ":" + strconv.Itoa(RecapYear()) }

// RecapBanner reports whether the Library shows the My Deezer Year banner: there is a story
// and its banner was not closed this year.
func RecapBanner() bool {
	pb, _ := config.LoadPlayback()
	return !slices.Contains(strings.Fields(pb.RecapDismissed), recapKey()) && RecapAvailable()
}

// DismissRecapBanner closes the banner for this account and year.
func DismissRecapBanner() {
	key := recapKey()
	savePlayback(func(pb *config.Playback) {
		if !slices.Contains(strings.Fields(pb.RecapDismissed), key) {
			pb.RecapDismissed = strings.TrimSpace(pb.RecapDismissed + " " + key)
		}
	})
}

// MonthBannerClosed reports whether the banner of the month (year, month 1-12) was closed for
// this account; DismissMonthBanner closes it. Kept with the year's (playback.json), so the
// banner stays closed across runs and on every host.
func MonthBannerClosed(year, month int) bool {
	pb, _ := config.LoadPlayback()
	return slices.Contains(strings.Fields(pb.RecapDismissed), monthKey(year, month))
}

func DismissMonthBanner(year, month int) {
	key := monthKey(year, month)
	savePlayback(func(pb *config.Playback) {
		if !slices.Contains(strings.Fields(pb.RecapDismissed), key) {
			pb.RecapDismissed = strings.TrimSpace(pb.RecapDismissed + " " + key)
		}
	})
}

func monthKey(year, month int) string {
	return UserID() + ":" + strconv.Itoa(year) + "-" + strconv.Itoa(month)
}

// RecapMuted is the deck's Mute, kept (playback.json); SetRecapMuted saves it.
func RecapMuted() bool {
	pb, _ := config.LoadPlayback()
	return pb.RecapMuted
}

func SetRecapMuted(on bool) { savePlayback(func(pb *config.Playback) { pb.RecapMuted = on }) }

// RecapOpened pauses playback while the deck shows; RecapClosed resumes it if it was playing.
func RecapOpened() {
	playing := State() == 2
	recap.Lock()
	recap.resume = playing
	recap.Unlock()
	if playing {
		Pause()
	}
}

func RecapClosed() {
	recap.Lock()
	resume := recap.resume
	recap.resume = false
	recap.Unlock()
	if resume && State() == 3 {
		Resume()
	}
}

// ParseLink is the item a Deezer link names (see deezer.ParseLink): "" when none.
func ParseLink(link string) (kind, id string) { return deezer.ParseLink(link) }

// RecapSound is what a host plays for a slide's sound: its content as it comes when it is an
// https URL, a track's 30-second preview when it is a track id, "" when there is nothing to play.
func RecapSound(content string) string {
	if strings.HasPrefix(content, "https://") {
		return content
	}
	if content == "" || strings.Trim(content, "0123456789") != "" {
		return ""
	}
	c, err := Online()
	if err != nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	u, err := c.PreviewURL(ctx, content)
	if err != nil || !strings.HasPrefix(u, "https://") {
		return ""
	}
	return u
}

// webPage is one of Deezer's web pages (a quiz, the AI playlist) as the app opens it: with the
// bridge's platform and version, the language and the theme. "" for "".
func webPage(raw, platform, lang string, dark bool) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	q := u.Query()
	if platform != "" {
		q.Set("platform", platform)
		q.Set("bridgeVersion", "6") // the version Deezer's app 9.0.29.1 announces
	}
	if lang != "" {
		q.Set("lang", lang)
	}
	theme := "light"
	if dark {
		theme = "dark"
	}
	q.Set("theme", theme)
	u.RawQuery = q.Encode()
	return u.String()
}

// recapScheme is how the frame page hands the host what the page asks: a navigation the host's
// filter cancels and reads with RecapAction.
const recapScheme = "purpledisc-recap:"

// WebFrame is the frame page for a desktop host holding one of Deezer's web features in web mode:
// kind "quiz" (id a playlist or "") or "aiplaylist"; at is where to load it: on that page's own
// host, so the page inside is same-origin with it (its cookies first-party) and framed. The page
// builds its web bridge only inside a frame (it posts {type, detail} to its parent); as a top-level
// page it has none, and its close button and links do nothing. "", "" when there is none.
func WebFrame(kind, id, lang string, dark bool) (page, at string) {
	src := WebPage(kind, id, "", lang, dark)
	u, err := url.Parse(src)
	if err != nil || u.Host == "" {
		return "", ""
	}
	return framePage(src, dark), "https://" + u.Host + "/purpledisc-frame"
}

func framePage(src string, dark bool) string {
	if src == "" {
		return ""
	}
	bg := "#fff"
	if dark {
		bg = "#000"
	}
	return strings.NewReplacer("{{src}}", html.EscapeString(src), "{{bg}}", bg, "{{scheme}}", recapScheme).Replace(recapFramePage)
}

const recapFramePage = `<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<style>html,body{margin:0;height:100%;overflow:hidden;background:{{bg}}}iframe{border:0;width:100%;height:100%;display:block}</style></head>
<body><iframe id="s" name="story" src="{{src}}" allow="autoplay; clipboard-write; fullscreen"></iframe><script>
(function () {
  var f = document.getElementById("s"), audio = null, muted = false, n = 0;
  function host(what, link) { location.href = "{{scheme}}" + what + (link ? "?" + encodeURIComponent(link) : ""); }
  function text(d) { return typeof d === "string" ? d : (d && (d.url || d.link)) || ""; }
  function stop() { if (audio) { audio.pause(); audio = null; } }
  function play(src) { stop(); audio = new Audio(src); audio.muted = muted; audio.play().catch(function () {}); }
  function preview(id) {
    var cb = "pdPreview" + (++n), s = document.createElement("script");
    window[cb] = function (t) { delete window[cb]; s.remove(); if (t && t.preview) play(t.preview); };
    s.src = "https://api.deezer.com/track/" + encodeURIComponent(id) + "?output=jsonp&callback=" + cb;
    document.head.appendChild(s);
  }
  addEventListener("message", function (e) {
    if (e.source !== f.contentWindow || !e.data) return;
    var d = e.data.detail;
    switch (e.data.type) {
      case "closeScreen": stop(); host("close"); break;
      case "openDeepLink": host("open", text(d)); break;
      case "setContentAsFavorite": host("like", text(d)); break;
      case "share": if (text(d) && navigator.clipboard) navigator.clipboard.writeText(text(d)); break;
      case "playAudio": var c = String((d && d.content) || ""); if (/^\d+$/.test(c)) preview(c); else if (c) play(c); break;
      case "stopAudio": stop(); break;
      case "muteAudio": muted = !!(d && d.isMuted); if (audio) audio.muted = muted; break;
    }
  });
})();
</script></body></html>`

// RecapAction reads a navigation from the frame page: "close", or "open" or "like" with the
// Deezer link it names (deezer:// as https://); "" for any other address.
func RecapAction(uri string) (action, link string) {
	rest, ok := strings.CutPrefix(uri, recapScheme)
	if !ok {
		return "", ""
	}
	action, q, _ := strings.Cut(rest, "?")
	link, _ = url.QueryUnescape(q)
	link = webLink(link)
	switch action {
	case "close":
		return action, ""
	case "open", "like":
		if link != "" {
			return action, link
		}
	}
	return "", ""
}

// FavoriteLink likes the item a Deezer link names (a framed page's setContentAsFavorite).
func FavoriteLink(link string) bool {
	kind, id := ParseLink(link)
	return kind != "" && SetItemFavorite(kind, id, true) == nil
}
