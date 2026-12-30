package history

import "strings"

// Bar is a count as a bar of blocks, 20 for the largest of all and the others by their share (the
// stats' weekday and hour rows of the text apps).
func Bar(n int, all []int) string {
	most := 1
	for _, v := range all {
		most = max(most, v)
	}
	return strings.Repeat("█", n*20/most)
}
