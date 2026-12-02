package cli

import (
	"bytes"
	"context"
	"errors"
	"testing"
	"testing/synctest"
)

var errBoom = errors.New("boom")

// failingSource yields n lines, then fails.
type failingSource struct{ n int }

type failWriter struct{}

// blockedSource never produces a line until released.
type blockedSource struct{ release chan struct{} }

func (f *failingSource) Scan() bool { f.n--; return f.n >= 0 }
func (*failingSource) Text() string { return "x" }
func (*failingSource) Err() error   { return errBoom }

func (failWriter) Write([]byte) (int, error) { return 0, errBoom }

func (b blockedSource) Scan() bool { <-b.release; return false }
func (blockedSource) Text() string { return "" }
func (blockedSource) Err() error   { return nil }

func TestSlugLinesPropagatesErrors(t *testing.T) {
	t.Parallel()

	t.Run("a read error", func(t *testing.T) {
		t.Parallel()

		var out bytes.Buffer
		if err := slugLines(t.Context(), &failingSource{n: 2}, &out); !errors.Is(err, errBoom) {
			t.Errorf("err = %v, want boom", err)
		}
	})

	t.Run("a write error", func(t *testing.T) {
		t.Parallel()

		if err := slugLines(t.Context(), &failingSource{n: 2}, failWriter{}); !errors.Is(err, errBoom) {
			t.Errorf("err = %v, want boom", err)
		}
	})
}

func TestSlugLinesStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(t.Context())
		src := blockedSource{release: make(chan struct{})}
		done := make(chan error, 1)

		go func() { done <- slugLines(ctx, src, &bytes.Buffer{}) }()

		synctest.Wait() // the writer goroutine is now blocked on the empty channel
		cancel()
		close(src.release)

		if err := <-done; !errors.Is(err, context.Canceled) {
			t.Errorf("err = %v, want context.Canceled", err)
		}
	})
}
