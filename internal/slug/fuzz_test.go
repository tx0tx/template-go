package slug_test

import (
	"testing"

	"github.com/tx0tx/template-go/internal/slug"
)

// FuzzMake checks the properties every slug must have, whatever the input. The
// seed corpus runs under `make test`; `make fuzz` explores beyond it.
func FuzzMake(f *testing.F) {
	for _, seed := range []string{"", "Hello World", "  --x--  ", "café", "\x00\xff", "a1 B2"} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, in string) {
		got := slug.Make(in)

		for _, r := range got {
			if (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '-' {
				t.Fatalf("Make(%q) = %q contains %q", in, got, r)
			}
		}

		if got != "" && (got[0] == '-' || got[len(got)-1] == '-') {
			t.Fatalf("Make(%q) = %q starts or ends with a hyphen", in, got)
		}

		if again := slug.Make(got); again != got {
			t.Fatalf("Make is not idempotent: Make(%q) = %q, then %q", in, got, again)
		}
	})
}
