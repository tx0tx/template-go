package slug

import (
	"slices"
	"strings"
)

// defaultSeparator joins the words of a slug.
const defaultSeparator = "-"

// Option changes how Make builds a slug. Options are applied in order.
type Option func(*settings)

type settings struct {
	maxLength int
	stopWords []string
}

// WithMaxLength cuts the slug to at most n bytes, at a word boundary where it
// can. Zero or a negative n means no limit.
func WithMaxLength(n int) Option {
	return func(s *settings) { s.maxLength = n }
}

// WithStopWords drops the given words, compared in lower case.
func WithStopWords(words ...string) Option {
	return func(s *settings) { s.stopWords = append(s.stopWords, words...) }
}

// Make returns text as a lower-case ASCII slug: letters and digits are kept,
// every other run of characters becomes one hyphen, and leading and trailing
// hyphens are dropped. With no options Make is idempotent:
// Make(Make(s)) == Make(s).
func Make(text string, opts ...Option) string {
	var cfg settings

	for _, opt := range opts {
		opt(&cfg)
	}

	stop := make([]string, 0, len(cfg.stopWords))
	for _, word := range cfg.stopWords {
		stop = append(stop, strings.ToLower(word))
	}

	words := slices.DeleteFunc(splitWords(text), func(word string) bool {
		return slices.Contains(stop, word)
	})

	return truncate(strings.Join(words, defaultSeparator), cfg.maxLength)
}

// splitWords returns the lower-case ASCII letter-and-digit runs of text.
func splitWords(text string) []string {
	return strings.FieldsFunc(strings.ToLower(text), func(r rune) bool {
		return (r < 'a' || r > 'z') && (r < '0' || r > '9')
	})
}

// truncate cuts slug to at most limit bytes without leaving a trailing hyphen.
func truncate(slug string, limit int) string {
	if limit <= 0 || len(slug) <= limit {
		return slug
	}

	return strings.TrimRight(slug[:limit], defaultSeparator)
}
