package domain

import "strings"

// SanitizeLog strips control characters from strings before logging
// to prevent log injection attacks (e.g. newlines or ANSI escape codes
// injected via JSON fields). Only printable characters and horizontal tab
// are preserved; all other control characters (0x00-0x08, 0x0b-0x1f, 0x7f
// and above) are removed.
func SanitizeLog(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\t' {
			return r
		}
		if r < 0x20 || r == 0x7f {
			return -1
		}
		return r
	}, s)
}
