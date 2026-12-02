package golden_test

import (
	"testing"

	"github.com/tx0tx/template-go/internal/golden"
)

func TestAssertMatchesTheStoredFile(t *testing.T) {
	t.Parallel()

	golden.Assert(t, "hello.txt", []byte("hello\n"))
}
