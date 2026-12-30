package engine

import "time"

// A new shuffle cycle plays the tracks heard in the last hour last (queue.Queue.Recent).
func init() { engineQ.Recent = recentlyPlayed }

// recentPlays is how far back recentlyPlayed reads the local history.
const recentPlays = 200

// recentlyPlayed is the ids of the tracks the local history has from the last hour.
func recentlyPlayed() map[string]bool {
	st := historyStore()
	if st == nil {
		return nil
	}
	entries, err := st.Recent(recentPlays)
	if err != nil {
		return nil
	}
	since := time.Now().Add(-time.Hour).Unix()
	ids := map[string]bool{}
	for _, e := range entries {
		if e.StartedAt >= since {
			ids[e.TrackID] = true
		}
	}
	return ids
}
