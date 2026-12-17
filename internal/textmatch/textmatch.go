// Package textmatch is the text filter the pickers share: a case-insensitive substring match in
// which * stands for any run of characters, so "3993*strang" finds AR3993__int__srt_18_strangulation_claims.
package textmatch

import "strings"

// Contains reports whether text contains pattern, ignoring case, with each * in pattern matching
// any run of characters (including none).
func Contains(text, pattern string) bool {
	text, pattern = strings.ToLower(text), strings.ToLower(pattern)
	for _, part := range strings.Split(pattern, "*") {
		i := strings.Index(text, part)
		if i < 0 {
			return false
		}
		text = text[i+len(part):]
	}
	return true
}
