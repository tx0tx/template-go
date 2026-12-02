package cli_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/cli"
	"github.com/tx0tx/template-go/internal/config"
)

type result struct {
	code        int
	out, errOut string
}

func execute(ctx context.Context, args ...string) result {
	var out, errOut bytes.Buffer

	code := cli.Execute(ctx, args, cli.Streams{In: strings.NewReader(""), Out: &out, Err: &errOut})

	return result{code: code, out: out.String(), errOut: errOut.String()}
}

func TestHelpAndVersion(t *testing.T) {
	t.Parallel()

	t.Run("--help lists the commands", func(t *testing.T) {
		t.Parallel()

		got := execute(t.Context(), "--help")
		if got.code != 0 || !strings.Contains(got.out, "serve") || !strings.Contains(got.out, "version") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("serve --help lists its flags", func(t *testing.T) {
		t.Parallel()

		got := execute(t.Context(), "serve", "--help")
		if got.code != 0 || !strings.Contains(got.out, "--addr") || !strings.Contains(got.out, "--pprof") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("version prints the build", func(t *testing.T) {
		t.Parallel()

		got := execute(t.Context(), "version")
		if got.code != 0 || !strings.HasPrefix(got.out, config.AppName+" ") {
			t.Errorf("got %+v", got)
		}
	})

	t.Run("an unknown command fails", func(t *testing.T) {
		t.Parallel()

		if got := execute(t.Context(), "nope"); got.code != cli.ExitError || got.errOut == "" {
			t.Errorf("got %+v", got)
		}
	})
}

func TestServeStopsWhenTheContextIsCanceled(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if got := execute(ctx, "serve", "--addr", "127.0.0.1:0"); got.code != cli.ExitOK {
		t.Errorf("serve with a canceled context = %+v, want a clean exit", got)
	}
}

func TestServeRejectsABadConfiguration(t *testing.T) {
	t.Parallel()

	got := execute(t.Context(), "serve", "--log-level", "loud")
	if got.code != cli.ExitUsage || !strings.Contains(got.errOut, "log.level") {
		t.Errorf("got %+v", got)
	}
}
