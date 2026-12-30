package deezer

// Music Together ("Shaker" in Deezer's app 9.0.29.1): a group of friends with a group playlist
// they fill together and a mix Deezer makes from their tastes once two or more have joined.
// Friends join through the group's link (measured 2026-12-06: a group made, read and left).

import (
	"encoding/json"
	"fmt"
	"strings"
)

// Group is a Music Together group. Ready is false until Deezer made its mix (one member: never);
// Playlist is the group playlist's id.
type Group struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Ready    bool     `json:"ready"`
	Members  []string `json:"members"`
	Playlist string   `json:"playlist,omitempty"`
	Link     string   `json:"link"`
}

// GroupLink is the link a friend opens to join a group, as the app shares it.
func GroupLink(id string) string { return "https://www.deezer.com/musictogether/group/" + id + "/join" }

// GroupFromLink is the group a join link names, "" when it names none.
func GroupFromLink(link string) string {
	_, rest, ok := strings.Cut(link, "/musictogether/group/")
	if !ok {
		return ""
	}
	// The id ends at the next "/", "?" or "#": a shared link may carry ?utm_source=….
	if i := strings.IndexAny(rest, "/?#"); i >= 0 {
		rest = rest[:i]
	}
	return rest
}

type pipeGroup struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	IsReady bool   `json:"isReady"`
	Curated *struct {
		ID string `json:"id"`
	} `json:"curatedTracklist"`
	Members *struct {
		Edges []struct {
			Node struct {
				Name string `json:"name"`
			} `json:"node"`
		} `json:"edges"`
	} `json:"members"`
}

const groupFields = `id name isReady curatedTracklist { id } members(first: 20) { edges { node { id name } } }`

func (p pipeGroup) group() Group {
	g := Group{ID: p.ID, Name: p.Name, Ready: p.IsReady, Members: []string{}, Link: GroupLink(p.ID)}
	if p.Curated != nil {
		g.Playlist = p.Curated.ID
	}
	if p.Members != nil {
		for _, e := range p.Members.Edges {
			g.Members = append(g.Members, e.Node.Name)
		}
	}
	return g
}

// Groups lists the account's Music Together groups.
func (c *Client) Groups() ([]Group, error) {
	var r struct {
		Me struct {
			Groups struct {
				Edges []struct {
					Node pipeGroup `json:"node"`
				} `json:"edges"`
			} `json:"musicTogetherGroups"`
		} `json:"me"`
	}
	if err := c.pipe("GetMyMusicTogetherGroups", `query GetMyMusicTogetherGroups { me { id musicTogetherGroups(first: 50) { edges { node { `+groupFields+` } } } } }`, nil, &r); err != nil {
		return nil, err
	}
	out := make([]Group, 0, len(r.Me.Groups.Edges))
	for _, e := range r.Me.Groups.Edges {
		out = append(out, e.Node.group())
	}
	return out, nil
}

// CreateGroup makes a group; name "" takes a name Deezer makes up, as the app offers one.
func (c *Client) CreateGroup(name string) (Group, error) {
	if name == "" {
		var n struct {
			Out struct {
				Name string `json:"name"`
			} `json:"musicTogetherGenerateGroupName"`
		}
		if err := c.pipe("MusicTogetherGenerateGroupName", `mutation MusicTogetherGenerateGroupName { musicTogetherGenerateGroupName { ... on MusicTogetherGenerateGroupNameOutput { name } } }`, nil, &n); err != nil {
			return Group{}, err
		}
		name = n.Out.Name
	}
	var r struct {
		Out struct {
			Group        *pipeGroup `json:"group"`
			LimitReached bool       `json:"hasReachedGroupsLimit"`
			BadName      bool       `json:"isInvalidGroupName"`
		} `json:"musicTogetherCreateGroup"`
	}
	q := `mutation MusicTogetherCreateGroup($groupName: String!) { musicTogetherCreateGroup(input: {name: $groupName}) { ... on MusicTogetherCreateGroupOutput { group { ` + groupFields + ` } } ... on MusicTogetherCreateGroupError { hasReachedGroupsLimit isInvalidGroupName } } }`
	if err := c.pipe("MusicTogetherCreateGroup", q, map[string]any{"groupName": name}, &r); err != nil {
		return Group{}, err
	}
	switch {
	case r.Out.Group != nil:
		return r.Out.Group.group(), nil
	case r.Out.LimitReached:
		return Group{}, fmt.Errorf("music together: groups limit reached")
	}
	return Group{}, fmt.Errorf("music together: name %q refused", name)
}

// groupChange runs a join, leave or mix refresh of group id.
func (c *Client) groupChange(op, input string, id string, extra map[string]any) error {
	in := map[string]any{"musicTogetherGroupId": id}
	for k, v := range extra {
		in[k] = v
	}
	field := strings.ToLower(op[:1]) + op[1:]
	return c.pipe(op, fmt.Sprintf(`mutation %s($input: %s!) { %s(input: $input) { __typename } }`, op, input, field), map[string]any{"input": in}, nil)
}

// JoinGroup joins the group a friend shared.
func (c *Client) JoinGroup(id string) error {
	return c.groupChange("MusicTogetherJoinGroup", "MusicTogetherJoinGroupInput", id, map[string]any{"doRefreshSuggestedTracklist": true})
}

// LeaveGroup leaves a group.
func (c *Client) LeaveGroup(id string) error {
	return c.groupChange("MusicTogetherLeaveGroup", "MusicTogetherLeaveGroupInput", id, nil)
}

// RefreshGroupMix asks Deezer for a new group mix.
func (c *Client) RefreshGroupMix(id string) error {
	return c.groupChange("MusicTogetherRefreshSuggestedTracklist", "MusicTogetherRefreshSuggestedTracklistInput", id, nil)
}

// GroupMix is a group's mix, empty until Deezer made it.
func (c *Client) GroupMix(id string) ([]Track, error) {
	var r struct {
		Group *struct {
			Suggested *struct {
				Tracklist *struct {
					Tracks struct {
						Edges []struct {
							Node struct {
								ID string `json:"id"`
							} `json:"node"`
						} `json:"edges"`
					} `json:"tracks"`
				} `json:"tracklist"`
			} `json:"suggestedTracklist"`
		} `json:"musicTogetherGroup"`
	}
	q := `query GetSuggestedTracks($musicTogetherGroupId: ID!) { musicTogetherGroup(musicTogetherGroupId: $musicTogetherGroupId) { id suggestedTracklist { tracklist { id tracks(first: 100) { edges { node { id } } } } } } }`
	if err := c.pipe("GetSuggestedTracks", q, map[string]any{"musicTogetherGroupId": id}, &r); err != nil {
		return nil, err
	}
	if r.Group == nil || r.Group.Suggested == nil || r.Group.Suggested.Tracklist == nil {
		return []Track{}, nil
	}
	ids := make([]string, 0, len(r.Group.Suggested.Tracklist.Tracks.Edges))
	for _, e := range r.Group.Suggested.Tracklist.Tracks.Edges {
		ids = append(ids, e.Node.ID)
	}
	return c.TracksByID(ids)
}

// TracksByID reads tracks by id in one gw call, in the order given.
func (c *Client) TracksByID(ids []string) ([]Track, error) {
	if len(ids) == 0 {
		return []Track{}, nil
	}
	body, _ := json.Marshal(map[string]any{"sng_ids": ids})
	b, err := c.gw("song.getListData", string(body))
	if err != nil {
		return nil, err
	}
	return parseGwTrackList(b)
}
