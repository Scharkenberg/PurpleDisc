package deezer

// What Deezer's app 9.0.29.1 offers beside the catalog, read as the app and the web player read
// it (measured 2026-12-06): My Deezer Month, the notification center, new releases, an album's
// other versions, an artist's biography and concerts, music quizzes and the AI playlist as
// Deezer's own web pages, the AI-content filter, track reports and Flow's genre tuning.

import (
	"encoding/json"
	"fmt"
	"html"
	"regexp"
	"strings"
)

// pipePicture is a Pipe picture read at 500 px (pictureField).
type pipePicture struct {
	URLs []string `json:"urls"`
}

// url is the picture's address, "" when it has none.
func (p *pipePicture) url() string {
	if p == nil || len(p.URLs) == 0 {
		return ""
	}
	return p.URLs[0]
}

const pictureField = `urls(pictureRequest: {height: 500, width: 500})`

// MonthRecap is one month of My Deezer Month: Available once Deezer unlocked it (in the
// following month), Seen once opened; Message and Picture are its preview ("" when locked).
type MonthRecap struct {
	Year      int    `json:"year"`
	Month     int    `json:"month"`
	Available bool   `json:"available"`
	Seen      bool   `json:"seen"`
	Message   string `json:"message,omitempty"`
	Picture   string `json:"picture,omitempty"`
}

// MonthRecaps lists the latest n months, newest first.
func (c *Client) MonthRecaps(n int) ([]MonthRecap, error) {
	var r struct {
		Me struct {
			UsageStats struct {
				MonthsPreviews []struct {
					Month, Year      int
					IsMonthAvailable bool
					IsMonthSeen      *bool
					VisualPreview    *struct {
						Message     string       `json:"message"`
						MainPicture *pipePicture `json:"mainPicture"`
					} `json:"visualPreview"`
				} `json:"monthsPreviews"`
			} `json:"usageStats"`
		} `json:"me"`
	}
	q := `query GetMyUsageStatsMonthsPreviewsQuery($first: Int) { me { id usageStats { monthsPreviews(first: $first) { id month year isMonthAvailable isMonthSeen visualPreview { message mainPicture { id ` + pictureField + ` } } } } } }`
	if err := c.pipe("GetMyUsageStatsMonthsPreviewsQuery", q, map[string]any{"first": n}, &r); err != nil {
		return nil, err
	}
	out := make([]MonthRecap, 0, len(r.Me.UsageStats.MonthsPreviews))
	for _, m := range r.Me.UsageStats.MonthsPreviews {
		mr := MonthRecap{Year: m.Year, Month: m.Month, Available: m.IsMonthAvailable, Seen: m.IsMonthSeen != nil && *m.IsMonthSeen}
		if v := m.VisualPreview; v != nil {
			mr.Message, mr.Picture = v.Message, v.MainPicture.url()
		}
		out = append(out, mr)
	}
	return out, nil
}

// MarkMonthRecapSeen marks a month as opened, as the app does when its story shows.
func (c *Client) MarkMonthRecapSeen(year, month int) error {
	q := `mutation MarkMonthUsageStatisticsAsSeen($monthInput: UpdateMonthSeenMetadataMutationInput!) { markMonthUsageStatisticsAsSeen(input: $monthInput) { __typename } }`
	return c.pipe("MarkMonthUsageStatisticsAsSeen", q, map[string]any{"monthInput": map[string]int{"month": month, "year": year}}, nil)
}

// WebPage is the address of one of Deezer's web features: "quiz" (Deezer's music quizzes;
// with a playlist id, a quiz on that playlist) or "aiplaylist" (a playlist made from a
// prompt). ErrNoRecap when Deezer offers none.
func (c *Client) WebPage(kind, id string) (string, error) {
	var op, q string
	vars := map[string]any{}
	switch kind {
	case "quiz":
		path := "blindtest"
		if id != "" {
			path += "/playlist/" + id
		}
		op, vars["path"] = "GetWebViewGameUrl", path
		q = `query GetWebViewGameUrl($path: String!) { webviewUrls { page: game(path: $path) { url } } }`
	case "aiplaylist":
		op, q = "GetWebViewAIPlaylistUrl", `query GetWebViewAIPlaylistUrl { webviewUrls { page: aiPlaylist { url } } }`
	default:
		return "", fmt.Errorf("web page: unknown kind %q", kind)
	}
	var r struct {
		WebviewUrls struct {
			Page *struct {
				URL string `json:"url"`
			} `json:"page"`
		} `json:"webviewUrls"`
	}
	if err := c.pipe(op, q, vars, &r); err != nil {
		return "", err
	}
	if p := r.WebviewUrls.Page; p != nil && p.URL != "" {
		return p.URL, nil
	}
	return "", ErrNoRecap
}

// Notification is an entry of the notification center: mostly a new release of an artist the
// account follows. Title, Subtitle and Footer come worded by Deezer; Kind and ID name the item
// it opens ("" when none).
type Notification struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Subtitle string `json:"subtitle,omitempty"`
	Footer   string `json:"footer,omitempty"`
	Picture  string `json:"picture,omitempty"`
	Kind     string `json:"kind,omitempty"`
	ItemID   string `json:"itemId,omitempty"`
	Date     string `json:"date"`
	Read     bool   `json:"read"`
}

// Notifications is the newest n entries of the notification center (gw notification.list, as
// the web player's bell reads it).
func (c *Client) Notifications(n int) ([]Notification, error) {
	body, _ := json.Marshal(map[string]any{"USER_ID": c.uid(), "LAST_NOTIFICATION_ID": 0, "NB": n})
	b, err := c.gw("notification.list", string(body))
	if err != nil {
		return nil, err
	}
	var r struct {
		Results struct {
			Data []struct {
				ID       string `json:"id"`
				Title    string `json:"title"`
				Subtitle string `json:"subtitle"`
				Footer   string `json:"footer"`
				URL      string `json:"url"`
				Date     string `json:"date"`
				Read     bool   `json:"read"`
				Picture  struct {
					MD5       string `json:"md5"`
					CoverType string `json:"cover_type"`
				} `json:"picture"`
			} `json:"data"`
		} `json:"results"`
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return nil, err
	}
	out := make([]Notification, 0, len(r.Results.Data))
	for _, d := range r.Results.Data {
		nt := Notification{ID: d.ID, Title: d.Title, Subtitle: d.Subtitle, Footer: d.Footer, Date: d.Date, Read: d.Read}
		if d.Picture.MD5 != "" && d.Picture.CoverType != "" {
			nt.Picture = fmt.Sprintf("https://cdn-images.dzcdn.net/images/%s/%s/500x500-000000-80-0-0.jpg", d.Picture.CoverType, d.Picture.MD5)
		}
		link := d.URL
		if strings.HasPrefix(link, "/") {
			link = "https://www.deezer.com" + link
		}
		nt.Kind, nt.ItemID = ParseLink(link)
		out = append(out, nt)
	}
	return out, nil
}

// pipeAlbum is an album as Pipe's collection fragments read it.
type pipeAlbum struct {
	ID           string       `json:"id"`
	DisplayTitle string       `json:"displayTitle"`
	Main         []string     `json:"mainContributorNames"`
	Cover        *pipePicture `json:"cover"`
}

const pipeAlbumFields = `id displayTitle mainContributorNames: contributorNames(roles: [MAIN]) cover { id ` + pictureField + ` }`

func (a pipeAlbum) album() Album {
	al := Album{ID: a.ID, Name: a.DisplayTitle, ArtworkURL: a.Cover.url()}
	for _, n := range a.Main {
		al.Artists = append(al.Artists, Artist{Name: n})
	}
	return al
}

type pipeAlbumEdges struct {
	Edges []struct {
		Node pipeAlbum `json:"node"`
	} `json:"edges"`
}

func (e pipeAlbumEdges) albums() []Album {
	out := make([]Album, 0, len(e.Edges))
	for _, x := range e.Edges {
		out = append(out, x.Node.album())
	}
	return out
}

// NewReleases is the account's new releases: albums and singles of the artists it follows.
func (c *Client) NewReleases(n int) ([]Album, error) {
	var r struct {
		Me struct {
			Recommendations struct {
				NewReleases pipeAlbumEdges `json:"newReleases"`
			} `json:"recommendations"`
		} `json:"me"`
	}
	q := `query GetMyNewReleases($first: Int) { me { id recommendations { newReleases(first: $first) { edges { node { ` + pipeAlbumFields + ` } } } } } }`
	if err := c.pipe("GetMyNewReleases", q, map[string]any{"first": n}, &r); err != nil {
		return nil, err
	}
	return r.Me.Recommendations.NewReleases.albums(), nil
}

// AlbumVersions is an album's other versions (deluxe, anniversary, live, ...).
func (c *Client) AlbumVersions(id string) ([]Album, error) {
	var r struct {
		Album *struct {
			AlternativeVersions pipeAlbumEdges `json:"alternativeVersions"`
		} `json:"album"`
	}
	q := `query GetAlbumPaginatedAlternativeVersions($albumId: String!, $first: Int) { album(albumId: $albumId) { id alternativeVersions(first: $first) { edges { node { ` + pipeAlbumFields + ` } } } } }`
	if err := c.pipe("GetAlbumPaginatedAlternativeVersions", q, map[string]any{"albumId": id, "first": 20}, &r); err != nil || r.Album == nil {
		return nil, err
	}
	return r.Album.AlternativeVersions.albums(), nil
}

// Concert is an artist's upcoming live event. Date is RFC 3339.
type Concert struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Date    string `json:"date"`
	Venue   string `json:"venue,omitempty"`
	City    string `json:"city,omitempty"`
	Country string `json:"country,omitempty"`
	// Where is the line every host shows under the name: venue, city and country.
	Where string `json:"where,omitempty"`
}

// ArtistAbout is an artist's biography and upcoming concerts.
type ArtistAbout struct {
	Bio      string    `json:"bio,omitempty"`
	Concerts []Concert `json:"concerts"`
}

// ArtistAbout reads an artist's biography (Deezer's full text) and its next concerts.
func (c *Client) ArtistAbout(id string) (ArtistAbout, error) {
	var r struct {
		Artist *struct {
			Bio *struct {
				Full    string `json:"full"`
				Summary string `json:"summary"`
			} `json:"bio"`
			Live *struct {
				Edges []struct {
					Node struct {
						ID          string `json:"id"`
						Name        string `json:"name"`
						StartDate   string `json:"startDate"`
						Venue       string `json:"venue"`
						CityName    string `json:"cityName"`
						CountryCode string `json:"countryCode"`
					} `json:"node"`
				} `json:"edges"`
			} `json:"liveEventsByProximity"`
		} `json:"artist"`
	}
	q := `query ArtistAbout($artistId: String!) { artist(artistId: $artistId) { id bio { summary full } liveEventsByProximity(first: 10) { edges { node { id name startDate venue cityName countryCode } } } } }`
	if err := c.pipePartial("ArtistAbout", q, map[string]any{"artistId": id}, &r); err != nil || r.Artist == nil {
		return ArtistAbout{Concerts: []Concert{}}, err
	}
	out := ArtistAbout{Concerts: []Concert{}}
	if b := r.Artist.Bio; b != nil {
		out.Bio = b.Full
		if out.Bio == "" {
			out.Bio = b.Summary
		}
		out.Bio = bioText(out.Bio)
	}
	if l := r.Artist.Live; l != nil {
		for _, e := range l.Edges {
			n := e.Node
			var where []string
			for _, s := range []string{n.Venue, n.CityName, n.CountryCode} {
				if s != "" {
					where = append(where, s)
				}
			}
			out.Concerts = append(out.Concerts, Concert{ID: n.ID, Name: n.Name, Date: n.StartDate, Venue: n.Venue, City: n.CityName,
				Country: n.CountryCode, Where: strings.Join(where, ", ")})
		}
	}
	return out, nil
}

// AIFilter reports whether the account hides AI-generated music from its recommendations.
func (c *Client) AIFilter() (bool, error) {
	var r struct {
		Me struct {
			Settings struct {
				On bool `json:"isFilterAIContentEnabled"`
			} `json:"settings"`
		} `json:"me"`
	}
	err := c.pipe("GetMyPrivateUserSettings", `query GetMyPrivateUserSettings { me { id settings { id isFilterAIContentEnabled } } }`, nil, &r)
	return r.Me.Settings.On, err
}

// SetAIFilter turns the AI-content filter on or off.
func (c *Client) SetAIFilter(on bool) error {
	op := "DisableFilterAIContent"
	if on {
		op = "EnableFilterAIContent"
	}
	field := strings.ToLower(op[:1]) + op[1:]
	return c.pipe(op, "mutation "+op+" { "+field+" { __typename } }", nil, nil)
}

var (
	breakTag  = regexp.MustCompile(`(?i)<br\s*/?>|</p>`)
	anyTag    = regexp.MustCompile(`<[^>]*>`)
	blankRuns = regexp.MustCompile(`\n{3,}`)
)

// bioText is Deezer's biography, which carries a few HTML tags, as plain text: what every host
// shows.
func bioText(s string) string {
	s = anyTag.ReplaceAllString(breakTag.ReplaceAllString(s, "\n"), "")
	s = strings.ReplaceAll(html.UnescapeString(s), "\r", "")
	return strings.TrimSpace(blankRuns.ReplaceAllString(s, "\n\n"))
}

// ReportTrack reports a problem with a track (a code of engine.TrackProblems) to Deezer's catalog team.
func (c *Client) ReportTrack(id, problem string) error {
	q := `mutation ReportCatalogIssue($trackIssue: CatalogIssueTrackInput) { reportCatalogIssue(input: {track: $trackIssue}) { __typename } }`
	return c.pipe("ReportCatalogIssue", q, map[string]any{"trackIssue": map[string]string{"id": id, "problem": problem}}, nil)
}

// FlowCluster is a genre a Flow may draw from: Artists names three of its artists.
type FlowCluster struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Artists []string `json:"artists"`
	On      bool     `json:"on"`
}

// FlowTuning is the genres of one Flow (a FlowMoods id), as its tuner lists them.
func (c *Client) FlowTuning(flow string) ([]FlowCluster, error) {
	var ids struct {
		FlowConfig struct {
			Raw []struct {
				ID string `json:"id"`
			} `json:"rawClusterConfigurations"`
		} `json:"flowConfig"`
	}
	if err := c.pipe("GetFlowConfigClustersIds", `query GetFlowConfigClustersIds($flowConfigId: String!) { flowConfig(flowConfigId: $flowConfigId) { id rawClusterConfigurations(filter: ALL) { id } } }`,
		map[string]any{"flowConfigId": flow}, &ids); err != nil {
		return nil, err
	}
	if len(ids.FlowConfig.Raw) == 0 {
		return []FlowCluster{}, nil
	}
	list := make([]string, len(ids.FlowConfig.Raw))
	for i, x := range ids.FlowConfig.Raw {
		list[i] = x.ID
	}
	var r struct {
		FlowConfig struct {
			Clusters []struct {
				ID        string `json:"id"`
				IsEnabled bool   `json:"isEnabled"`
				Cluster   struct {
					Title   string `json:"title"`
					Artists []struct {
						Name string `json:"name"`
					} `json:"artists"`
				} `json:"cluster"`
			} `json:"clusterConfigurationsByIds"`
		} `json:"flowConfig"`
	}
	q := `query GetFlowConfigClustersCollectionByIds($flowConfigId: String!, $clusterIds: [String!]!) { flowConfig(flowConfigId: $flowConfigId) { id clusterConfigurationsByIds(ids: $clusterIds) { id isEnabled cluster { id title artists(limit: 3) { id name } } } } }`
	if err := c.pipe("GetFlowConfigClustersCollectionByIds", q, map[string]any{"flowConfigId": flow, "clusterIds": list}, &r); err != nil {
		return nil, err
	}
	out := make([]FlowCluster, 0, len(r.FlowConfig.Clusters))
	for _, x := range r.FlowConfig.Clusters {
		fc := FlowCluster{ID: x.ID, Title: x.Cluster.Title, On: x.IsEnabled, Artists: []string{}}
		for _, a := range x.Cluster.Artists {
			fc.Artists = append(fc.Artists, a.Name)
		}
		out = append(out, fc)
	}
	return out, nil
}

// SetFlowTuning turns genres of a Flow on or off (cluster id → on).
func (c *Client) SetFlowTuning(flow string, set map[string]bool) error {
	clusters := make([]map[string]any, 0, len(set))
	for id, on := range set {
		clusters = append(clusters, map[string]any{"clusterId": id, "isEnabled": on, "isEditedByUser": true})
	}
	q := `mutation UpdateFlowConfigClusters($input: UpdateFlowConfigClustersInput!) { updateFlowConfigClusters(input: $input) { __typename } }`
	return c.pipe("UpdateFlowConfigClusters", q, map[string]any{"input": map[string]any{"flowConfigId": flow, "clusters": clusters}}, nil)
}

// ResetFlowTuning gives a Flow Deezer's own genres back.
func (c *Client) ResetFlowTuning(flow string) error {
	q := `mutation ResetFlowConfigClusters($input: ResetFlowConfigClustersInput!) { resetFlowConfigClusters(input: $input) { __typename } }`
	return c.pipe("ResetFlowConfigClusters", q, map[string]any{"input": map[string]string{"flowConfigId": flow}}, nil)
}
