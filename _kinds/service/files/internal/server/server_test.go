package server_test

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/tx0tx/template-go/internal/config"
	"github.com/tx0tx/template-go/internal/server"
)

var errNotReady = errors.New("database is down")

func newServer(pprof bool, opts ...server.Option) *server.Server {
	cfg := config.Default().Server
	cfg.Pprof = pprof

	return server.New(&cfg, slog.New(slog.DiscardHandler), opts...)
}

func get(t *testing.T, url string) int {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, http.NoBody)
	if err != nil {
		t.Fatal(err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	defer resp.Body.Close() //nolint:errcheck // nothing to do when closing a test response fails

	return resp.StatusCode
}

func TestHandler(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		pprof  bool
		path   string
		method string
		want   int
	}{
		{name: "healthz is up before serving starts", path: "/healthz", method: http.MethodGet, want: http.StatusOK},
		{name: "readyz is not ready before serving starts", path: "/readyz", method: http.MethodGet, want: http.StatusServiceUnavailable},
		{name: "pprof is off by default", path: "/debug/pprof/", method: http.MethodGet, want: http.StatusNotFound},
		{name: "pprof is served when enabled", pprof: true, path: "/debug/pprof/", method: http.MethodGet, want: http.StatusOK},
		{name: "healthz only answers GET", path: "/healthz", method: http.MethodPost, want: http.StatusMethodNotAllowed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			rec := httptest.NewRecorder()
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)

			newServer(tt.pprof).Handler().ServeHTTP(rec, req)

			if rec.Code != tt.want {
				t.Errorf("%s %s = %d, want %d", tt.method, tt.path, rec.Code, tt.want)
			}
		})
	}
}

func TestMiddlewareWrapsEveryRoute(t *testing.T) {
	t.Parallel()

	wrapped := false
	srv := newServer(false, server.WithMiddleware(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			wrapped = true

			next.ServeHTTP(w, r)
		})
	}))

	srv.Handler().ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody))

	if !wrapped {
		t.Error("middleware did not run")
	}
}

func TestWithRouteServesTheHandler(t *testing.T) {
	t.Parallel()

	srv := newServer(false, server.WithRoute("GET /hello", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTeapot)
	})))

	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/hello", http.NoBody))

	if rec.Code != http.StatusTeapot {
		t.Errorf("GET /hello = %d, want 418", rec.Code)
	}
}

func TestRunServesThenStopsWhenCanceled(t *testing.T) {
	t.Parallel()

	srv := newServer(false)

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	done := make(chan error, 1)

	go func() { done <- srv.Serve(ctx, ln) }()

	<-srv.Ready()

	base := "http://" + ln.Addr().String()
	if code := get(t, base+"/healthz"); code != http.StatusOK {
		t.Errorf("/healthz = %d", code)
	}

	if code := get(t, base+"/readyz"); code != http.StatusOK {
		t.Errorf("/readyz = %d, want 200 once serving", code)
	}

	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Serve returned %v after cancel, want nil", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("Serve did not stop after its context was canceled")
	}
}

func TestReadinessCheckFailsReadyz(t *testing.T) {
	t.Parallel()

	srv := newServer(false, server.WithReadiness(func(context.Context) error { return errNotReady }))

	var lc net.ListenConfig

	ln, err := lc.Listen(t.Context(), "tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	go func() { _ = srv.Serve(ctx, ln) }() //nolint:errcheck // the test ends by canceling ctx

	<-srv.Ready()

	if code := get(t, "http://"+ln.Addr().String()+"/readyz"); code != http.StatusServiceUnavailable {
		t.Errorf("/readyz = %d, want 503 while the check fails", code)
	}
}

func TestRunReportsAListenError(t *testing.T) {
	t.Parallel()

	cfg := config.Default().Server
	cfg.Addr = "256.0.0.1:99999"

	srv := server.New(&cfg, slog.New(slog.DiscardHandler))
	if err := srv.Run(t.Context()); err == nil {
		t.Error("Run succeeded on an invalid address")
	}
}
