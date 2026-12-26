// Package text trims and truncates strings for CLI output.
package text

import "strings"

// Truncate cuts s to at most n runes, ending with an ellipsis when it had to
// cut.
func Truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

// FirstLine returns the first line of s, trimmed and capped at 120 runes.
func FirstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	return Truncate(s, 120)
}

// Snippet trims b and caps it at n runes, for error messages.
func Snippet(b []byte, n int) string {
	return Truncate(strings.TrimSpace(string(b)), n)
}
