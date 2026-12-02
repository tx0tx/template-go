package version_test

import (
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/version"
)

func TestGet(t *testing.T) {
	t.Parallel()

	info := version.Get()
	if info.Version == "" || info.GoVersion == "" {
		t.Errorf("Get() = %+v, want a version and a Go version", info)
	}

	if !strings.Contains(info.String(), info.Version) {
		t.Errorf("String() = %q does not contain the version %q", info.String(), info.Version)
	}
}

func TestInfoString(t *testing.T) {
	t.Parallel()

	got := version.Info{Version: "v1.2.3", Commit: "abc", Date: "2026-01-02", GoVersion: "go1.27.4"}.String()
	if want := "v1.2.3, commit abc, built 2026-01-02, go1.27.4"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}
