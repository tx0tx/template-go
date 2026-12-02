package cli_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/cli"
	"github.com/tx0tx/template-go/internal/config"
	"github.com/tx0tx/template-go/internal/golden"
)

type result struct {
	code        int
	out, errOut string
}

func execute(ctx context.Context, stdin string, args ...string) result {
	var out, errOut bytes.Buffer

	code := cli.Execute(ctx, args, cli.Streams{In: strings.NewReader(stdin), Out: &out, Err: &errOut})

	return result{code: code, out: out.String(), errOut: errOut.String()}
}

func TestHelpAndVersion(t *testing.T) {
	t.Parallel()

	t.Run("--help lists the commands", func(t *testing.T) {
		t.Parallel()

		got := execute(t.Context(), "", "--help")
		if got.code != 0 || !strings.Contains(got.out, "slug") || !strings.Contains(got.out, "version") ||
			!strings.Contains(got.out, "--log-level") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("version prints the build", func(t *testing.T) {
		t.Parallel()

		got := execute(t.Context(), "", "version")
		if got.code != 0 || !strings.HasPrefix(got.out, config.AppName+" ") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("an unknown command fails", func(t *testing.T) {
		t.Parallel()

		if got := execute(t.Context(), "", "nope"); got.code != cli.ExitError || got.errOut == "" {
			t.Errorf("got %+v", got)
		}
	})
}

func TestSlug(t *testing.T) {
	t.Parallel()

	t.Run("arguments", func(t *testing.T) {
		t.Parallel()

		if got := execute(t.Context(), "", "slug", "Hello,", "World"); got.code != 0 || got.out != "hello-world\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("standard input, line by line", func(t *testing.T) {
		t.Parallel()

		if got := execute(t.Context(), "A b\nC d\n", "slug"); got.code != 0 || got.out != "a-b\nc-d\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("a canceled context stops with the interrupt code", func(t *testing.T) {
		t.Parallel()

		ctx, cancel := context.WithCancel(t.Context())
		cancel()

		if got := execute(ctx, "a\nb\nc\n", "slug"); got.code != cli.ExitInterrupt {
			t.Errorf("got %+v", got)
		}
	})
}

// The precedence tests set the environment, which is process-wide, so they
// cannot run in parallel.
func TestPrecedence(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "cfg.yaml")

	if err := os.WriteFile(file, []byte("slug:\n  max_length: 3\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Chdir(dir)
	t.Setenv("HOME", dir)
	t.Setenv("XDG_CONFIG_HOME", dir)

	const input = "abcdefghij"

	t.Run("default has no limit", func(t *testing.T) { //nolint:paralleltest // shares the serial parent environment
		if got := execute(t.Context(), "", "slug", input); got.out != input+"\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("file beats default", func(t *testing.T) { //nolint:paralleltest // shares the serial parent environment
		if got := execute(t.Context(), "", "--config", file, "slug", input); got.out != "abc\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("env beats file, from a nested key", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_SLUG_MAX_LENGTH", "5")

		if got := execute(t.Context(), "", "--config", file, "slug", input); got.out != "abcde\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("flag beats env", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_SLUG_MAX_LENGTH", "5")

		if got := execute(t.Context(), "", "--config", file, "slug", "--max-length", "7", input); got.out != "abcdefg\n" {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("durations parse from the environment", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_SLUG_TIMEOUT", "1m")

		if got := execute(t.Context(), "", "slug", input); got.code != 0 {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("an invalid value is a usage error naming the key", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_LOG_LEVEL", "loud")

		got := execute(t.Context(), "", "slug", input)
		if got.code != cli.ExitUsage || !strings.Contains(got.errOut, "log.level") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("version ignores a broken configuration", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_LOG_LEVEL", "loud")

		if got := execute(t.Context(), "", "version"); got.code != 0 {
			t.Errorf("got %+v", got)
		}
	})
}

func TestHelpGolden(t *testing.T) {
	t.Parallel()

	golden.Assert(t, "help.txt", []byte(execute(t.Context(), "", "--help").out))
	golden.Assert(t, "slug-help.txt", []byte(execute(t.Context(), "", "slug", "--help").out))
}
