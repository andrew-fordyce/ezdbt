package ui

import (
	"fmt"
	"strconv"
	"strings"
	"unicode/utf8"
)

// A Cell is one piece of text in a table, with an optional colour name ("" = default colour).
type Cell struct{ Text, Color string }

// Table prints a table with dynamically sized columns. Each row is a slice of cells, one per header.
// With withIndex, a 1-based "ID" column is added on the left.
// Prints nothing if there are no rows.
func Table(title string, headers []string, rows [][]Cell, withIndex bool) {
	if len(rows) == 0 {
		return
	}
	if withIndex {
		headers = append([]string{"ID"}, headers...)
		indexed := make([][]Cell, len(rows))
		for i, r := range rows {
			indexed[i] = append([]Cell{{Text: strconv.Itoa(i + 1)}}, r...)
		}
		rows = indexed
	}

	widths := make([]int, len(headers))
	for c, h := range headers {
		widths[c] = utf8.RuneCountInString(h)
	}
	for _, r := range rows {
		for c, ce := range r {
			widths[c] = max(widths[c], utf8.RuneCountInString(ce.Text))
		}
	}
	total := 2 * (len(headers) - 1)
	for _, w := range widths {
		total += w
	}
	sep := strings.Repeat("-", total)
	last := len(headers) - 1

	fit := func(text string, c int) string {
		if c == last {
			return text
		}
		return Pad(text, widths[c]) + "  "
	}

	if title != "" {
		fmt.Println()
		Say("Gray", title)
	}
	Say("DarkGray", sep)
	for c, h := range headers {
		SayInline("DarkGray", fit(h, c))
	}
	fmt.Println()
	Say("DarkGray", sep)
	for _, r := range rows {
		for c, ce := range r {
			SayInline(ce.Color, fit(ce.Text, c))
		}
		fmt.Println()
	}
	Say("DarkGray", sep)
}
