package slug

import (
	"strings"
	"unicode"
)

// separator joins the words of a slug.
const separator = '-'

// Make returns text as a lower-case ASCII slug: letters and digits are kept,
// every other run of characters becomes one hyphen, and leading and trailing
// hyphens are dropped. Make is idempotent: Make(Make(s)) == Make(s).
func Make(text string) string {
	var out strings.Builder

	pending := false

	for _, r := range text {
		switch {
		case isWordRune(r):
			if pending && out.Len() > 0 {
				out.WriteRune(separator)
			}

			pending = false

			out.WriteRune(unicode.ToLower(r))
		default:
			pending = true
		}
	}

	return out.String()
}

// isWordRune reports whether r is an ASCII letter or digit.
func isWordRune(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9'
}
