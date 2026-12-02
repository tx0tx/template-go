package templatego_test

import (
	"testing"

	"github.com/tx0tx/template-go/pkg/templatego"
)

func TestSlug(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		in   string
		opts []templatego.Option
		want string
	}{
		{name: "empty input gives an empty slug", in: "", want: ""},
		{name: "words are lower-cased and joined by a hyphen", in: "Hello World", want: "hello-world"},
		{name: "runs of punctuation collapse to one hyphen", in: "a --  b!!c", want: "a-b-c"},
		{name: "non-ASCII letters act as separators", in: "café au lait", want: "caf-au-lait"},
		{name: "max length cuts at the limit", in: "hello world", opts: []templatego.Option{templatego.WithMaxLength(8)}, want: "hello-wo"},
		{
			name: "max length never leaves a trailing hyphen",
			in:   "hello world",
			opts: []templatego.Option{templatego.WithMaxLength(6)},
			want: "hello",
		},
		{name: "stop words are dropped", in: "The Cat", opts: []templatego.Option{templatego.WithStopWords("the")}, want: "cat"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := templatego.Slug(tt.in, tt.opts...); got != tt.want {
				t.Errorf("Slug(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func BenchmarkSlug(b *testing.B) {
	for b.Loop() {
		templatego.Slug("The Quick, Brown Fox Jumps Over The Lazy Dog 12345", templatego.WithMaxLength(32))
	}
}
