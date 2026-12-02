package logging_test

import (
	"bytes"
	"errors"
	"strings"
	"testing"

	"github.com/tx0tx/template-go/internal/logging"
)

func TestNew(t *testing.T) {
	t.Parallel()

	t.Run("json at info drops debug records", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		logger, err := logging.New(&buf, "info", logging.FormatJSON)
		if err != nil {
			t.Fatal(err)
		}

		logger.Debug("hidden")
		logger.Info("shown")

		out := buf.String()
		if strings.Contains(out, "hidden") || !strings.Contains(out, `"msg":"shown"`) {
			t.Errorf("unexpected output %q", out)
		}
	})

	t.Run("text format", func(t *testing.T) {
		t.Parallel()

		var buf bytes.Buffer

		logger, err := logging.New(&buf, "debug", logging.FormatText)
		if err != nil {
			t.Fatal(err)
		}

		logger.Debug("hello")

		if !strings.Contains(buf.String(), "msg=hello") {
			t.Errorf("unexpected output %q", buf.String())
		}
	})

	t.Run("bad level", func(t *testing.T) {
		t.Parallel()

		if _, err := logging.New(&bytes.Buffer{}, "loud", logging.FormatText); err == nil {
			t.Error("accepted level loud")
		}
	})

	t.Run("bad format", func(t *testing.T) {
		t.Parallel()

		if _, err := logging.New(&bytes.Buffer{}, "info", "xml"); !errors.Is(err, logging.ErrUnknownFormat) {
			t.Errorf("err = %v, want ErrUnknownFormat", err)
		}
	})
}
