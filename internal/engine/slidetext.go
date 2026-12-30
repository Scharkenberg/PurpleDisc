package engine

// Slides as plain text, for the hosts that draw them as lines (the terminal app and Win32).

import (
	"fmt"
	"strings"
	"time"
)

// Line is a row as one line: its rank and title, subtitle, value and place.
func (r SlideRow) Line() string {
	line := r.Title
	if r.Rank > 0 {
		line = fmt.Sprintf("%d. %s", r.Rank, r.Title)
	}
	if r.Subtitle != "" {
		line += " — " + r.Subtitle
	}
	if r.Value != "" {
		line += " · " + r.Value
	}
	if r.Of > 0 && r.Place > 0 {
		line += fmt.Sprintf(" (%d/%d)", r.Place, r.Of)
	}
	return line
}

// CalendarLine is a calendar slide as days listened per month, "" for any other slide.
func (s Slide) CalendarLine() string {
	if len(s.Days) == 0 {
		return ""
	}
	y, day := RecapYear(), 0
	var months []string
	for mo := 1; mo <= len(s.Months) && mo <= 12; mo++ {
		n := time.Date(y, time.Month(mo)+1, 0, 0, 0, 0, 0, time.UTC).Day()
		on := 0
		for d := 0; d < n && day < len(s.Days); d, day = d+1, day+1 {
			if s.Days[day] > 0 {
				on++
			}
		}
		months = append(months, fmt.Sprintf("%s %d", s.Months[mo-1], on))
	}
	return strings.Join(months, " · ")
}
