package app_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/tx0tx/template-go/internal/app"
)

var errBrokenPipe = errors.New("broken pipe")

type failWriter struct{}

func (failWriter) Write([]byte) (int, error) { return 0, errBrokenPipe }

func TestRun(t *testing.T) {
	t.Parallel()

	t.Run("prints the slug of the joined arguments", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer

		code := app.Run([]string{"Hello", "World"}, &stdout, &stderr)

		if code != 0 || stdout.String() != "hello-world\n" || stderr.Len() != 0 {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("no arguments is a usage error", func(t *testing.T) {
		t.Parallel()

		var stdout, stderr bytes.Buffer

		code := app.Run(nil, &stdout, &stderr)

		if code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
			t.Errorf("got code %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
		}
	})

	t.Run("a failing stdout is reported", func(t *testing.T) {
		t.Parallel()

		var stderr bytes.Buffer

		code := app.Run([]string{"x"}, failWriter{}, &stderr)

		if code != 2 || !bytes.Contains(stderr.Bytes(), []byte("broken pipe")) {
			t.Errorf("got code %d, stderr %q", code, stderr.String())
		}
	})
}
