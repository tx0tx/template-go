package telemetry_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/tx0tx/template-go/internal/config"
	"github.com/tx0tx/template-go/internal/telemetry"
)

func TestDisabledTelemetryExportsNothing(t *testing.T) {
	t.Parallel()

	cfg := config.Default().Telemetry

	tel, err := telemetry.New(t.Context(), &cfg, "v0.0.0")
	if err != nil {
		t.Fatalf("New() = %v", err)
	}

	handled := false
	handler := tel.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { handled = true }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/x", http.NoBody))

	if !handled {
		t.Error("the wrapped handler did not run")
	}

	if err := tel.Shutdown(t.Context()); err != nil {
		t.Errorf("Shutdown() = %v", err)
	}
}

func TestEnabledTelemetryExportsToTheCollector(t *testing.T) {
	t.Parallel()

	var (
		mu    sync.Mutex
		paths []string
	)

	collector := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()

		paths = append(paths, r.URL.Path)

		mu.Unlock()

		w.WriteHeader(http.StatusOK)
	}))
	defer collector.Close()

	cfg := config.Default().Telemetry
	cfg.Endpoint = strings.TrimPrefix(collector.URL, "http://")
	cfg.Insecure = true

	tel, err := telemetry.New(t.Context(), &cfg, "v1.2.3")
	if err != nil {
		t.Fatalf("New() = %v", err)
	}

	handler := tel.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/work", http.NoBody))

	if err := tel.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown() = %v", err)
	}

	mu.Lock()
	defer mu.Unlock()

	got := strings.Join(paths, " ")
	if !strings.Contains(got, "/v1/traces") || !strings.Contains(got, "/v1/metrics") {
		t.Errorf("the collector saw %q, want a trace export and a metric export", got)
	}
}

func TestProbesAreNotTraced(t *testing.T) {
	t.Parallel()

	var (
		mu       sync.Mutex
		exported bool
	)

	collector := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v1/traces" {
			mu.Lock()
			exported = true
			mu.Unlock()
		}
	}))
	defer collector.Close()

	cfg := config.Default().Telemetry
	cfg.Endpoint = strings.TrimPrefix(collector.URL, "http://")
	cfg.Insecure = true

	tel, err := telemetry.New(t.Context(), &cfg, "v1")
	if err != nil {
		t.Fatal(err)
	}

	handler := tel.Middleware(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	handler.ServeHTTP(httptest.NewRecorder(), httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/healthz", http.NoBody))

	if err := tel.Shutdown(t.Context()); err != nil {
		t.Fatal(err)
	}

	mu.Lock()
	defer mu.Unlock()

	if exported {
		t.Error("a probe request produced a span")
	}
}
