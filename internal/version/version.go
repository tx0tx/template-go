// Package version reports what build of the program is running.
package version

import (
	"runtime/debug"
	"strings"
)

// devVersion is reported when nothing better is known.
const devVersion = "dev"

// Set at link time by the Makefile and by the release workflow:
//
//	-X <module>/internal/version.version=v1.2.3
//
// They must be package variables for the linker to set them.
//
//nolint:gochecknoglobals // set by -ldflags at link time
var (
	version = ""
	commit  = ""
	date    = ""
)

// Info describes one build.
type Info struct {
	Version   string
	Commit    string
	Date      string
	GoVersion string
}

// String renders the build as one line.
func (i Info) String() string {
	parts := []string{i.Version}

	if i.Commit != "" {
		parts = append(parts, "commit "+i.Commit)
	}

	if i.Date != "" {
		parts = append(parts, "built "+i.Date)
	}

	parts = append(parts, i.GoVersion)

	return strings.Join(parts, ", ")
}

// Get returns the build information. Values injected with -ldflags win; the
// rest come from the build information the Go toolchain embeds, so a binary
// made by `go install module@v1.2.3` still reports v1.2.3.
func Get() Info {
	info := Info{Version: version, Commit: commit, Date: date, GoVersion: ""}

	build, ok := debug.ReadBuildInfo()
	if !ok {
		return withDefault(info)
	}

	info.GoVersion = build.GoVersion

	if info.Version == "" && build.Main.Version != "" && build.Main.Version != "(devel)" {
		info.Version = build.Main.Version
	}

	for _, setting := range build.Settings {
		switch setting.Key {
		case "vcs.revision":
			if info.Commit == "" {
				info.Commit = setting.Value
			}
		case "vcs.time":
			if info.Date == "" {
				info.Date = setting.Value
			}
		}
	}

	return withDefault(info)
}

func withDefault(info Info) Info {
	if info.Version == "" {
		info.Version = devVersion
	}

	return info
}
