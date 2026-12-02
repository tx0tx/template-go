package slug_test

import (
	"testing"

	"github.com/tx0tx/template-go/internal/slug"
)

func TestMake(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		want string
	}{
		{name: "empty input gives an empty slug", in: "", want: ""},
		{name: "words are lower-cased and joined by a hyphen", in: "Hello World", want: "hello-world"},
		{name: "runs of punctuation collapse to one hyphen", in: "a --  b!!c", want: "a-b-c"},
		{name: "leading and trailing separators are dropped", in: "  --Go!  ", want: "go"},
		{name: "digits are kept", in: "Go 1.27", want: "go-1-27"},
		{name: "non-ASCII letters act as separators", in: "café au lait", want: "caf-au-lait"},
		{name: "only separators gives an empty slug", in: "!!! ???", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := slug.Make(tt.in); got != tt.want {
				t.Errorf("Make(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestMakeOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		opts []slug.Option
		want string
	}{
		{name: "max length cuts at the limit", in: "hello world", opts: []slug.Option{slug.WithMaxLength(8)}, want: "hello-wo"},
		{name: "max length never leaves a trailing hyphen", in: "hello world", opts: []slug.Option{slug.WithMaxLength(6)}, want: "hello"},
		{name: "zero max length means no limit", in: "hello world", opts: []slug.Option{slug.WithMaxLength(0)}, want: "hello-world"},
		{
			name: "stop words are dropped case-insensitively",
			in:   "The Cat and THE Hat",
			opts: []slug.Option{slug.WithStopWords("the", "AND")},
			want: "cat-hat",
		},
		{
			name: "options combine",
			in:   "The quick brown fox",
			opts: []slug.Option{slug.WithStopWords("the"), slug.WithMaxLength(9)},
			want: "quick-bro",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := slug.Make(tt.in, tt.opts...); got != tt.want {
				t.Errorf("Make(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func BenchmarkMake(b *testing.B) {
	const text = "The Quick, Brown Fox Jumps Over The Lazy Dog 12345"

	for b.Loop() {
		slug.Make(text, slug.WithStopWords("the"), slug.WithMaxLength(32))
	}
}
