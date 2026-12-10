package ui

import (
	"fmt"
	"strconv"
	"time"
)

// Truncate shortens text to at most `limit` characters, ending in "..."
func Truncate(s string, limit int) string {
	r := []rune(s)
	switch {
	case len(r) <= limit:
		return s
	case limit == 0:
		return ""
	case limit < 4:
		return string(r[:limit])
	}
	return string(r[:limit-3]) + "..."
}

// Age renders a number of seconds as "45m", "3h 20m" or "2d 4h".
func Age(secs float64) string {
	d := time.Duration(secs) * time.Second
	switch {
	case d < time.Hour:
		return strconv.Itoa(int(d.Minutes())) + "m"
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd %dh", int(d.Hours())/24, int(d.Hours())%24)
}
