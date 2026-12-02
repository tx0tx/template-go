// Package golden compares test output with files under testdata/golden and
// rewrites them when the test binary runs with -update.
package golden

import (
	"bytes"
	"flag"
	"os"
	"path/filepath"
	"testing"
)

const (
	dirPerm  = 0o755
	filePerm = 0o644
)

//nolint:gochecknoglobals // a test flag must be registered at package level
var update = flag.Bool("update", false, "rewrite the golden files instead of comparing")

// Assert fails the test unless got equals testdata/golden/<name>. With -update
// it writes the file instead.
func Assert(t *testing.T, name string, got []byte) {
	t.Helper()

	path := filepath.Join("testdata", "golden", filepath.FromSlash(name))

	if *update {
		if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
			t.Fatalf("create golden directory: %v", err)
		}

		if err := os.WriteFile(path, got, filePerm); err != nil {
			t.Fatalf("write golden file %s: %v", path, err)
		}

		return
	}

	want, err := os.ReadFile(path) //nolint:gosec // path is built from a test-supplied name under testdata
	if err != nil {
		t.Fatalf("read golden file %s (run the test with -update to create it): %v", path, err)
	}

	if !bytes.Equal(want, got) {
		t.Errorf("%s differs from the golden file; run the test with -update to accept.\n--- want\n%s\n--- got\n%s", name, want, got)
	}
}
