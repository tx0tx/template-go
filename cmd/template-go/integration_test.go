//go:build integration

package main_test

import (
	"os/exec"
	"strings"
	"testing"
)

// TestBuiltBinary builds the real binary, with the same link flags as the
// Makefile, and runs it. Run with `make test-integration`.
func TestBuiltBinary(t *testing.T) {
	t.Parallel()

	bin := t.TempDir() + "/app"

	build := exec.CommandContext(t.Context(), "go", "build", "-o", bin, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}

	out, err := exec.CommandContext(t.Context(), bin, "slug", "Hello World").Output() //nolint:gosec // the binary was just built
	if err != nil || strings.TrimSpace(string(out)) != "hello-world" {
		t.Errorf("slug output = %q, %v", out, err)
	}
}
