// Package truncate implements UTF-8 safe string truncation.
package truncate

// String truncates s to at most max runes, appending "..." when truncated.
func String(s string, max int) string {
	if max <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	if max <= 3 {
		return string(r[:max])
	}
	return string(r[:max-3]) + "..."
}
