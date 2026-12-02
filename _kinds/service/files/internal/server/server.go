package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/http/pprof"
	"sync/atomic"

	"github.com/tx0tx/template-go/internal/config"
)

// Server serves HTTP until its context is canceled.
type Server struct {
	cfg       *config.Server
	logger    *slog.Logger
	readiness func(context.Context) error
	wrap      func(http.Handler) http.Handler
	routes    []route
	ready     atomic.Bool
	readyCh   chan struct{}
}

// Option configures a Server.
type Option func(*Server)

type route struct {
	pattern string
	handler http.Handler
}

// WithRoute serves handler at pattern, in addition to the built-in endpoints.
func WithRoute(pattern string, handler http.Handler) Option {
	return func(s *Server) { s.routes = append(s.routes, route{pattern: pattern, handler: handler}) }
}

// WithReadiness adds a check that /readyz runs on every request, for example a
// database ping. A non-nil error makes the server report not ready.
func WithReadiness(check func(context.Context) error) Option {
	return func(s *Server) { s.readiness = check }
}

// WithMiddleware wraps the whole handler, for example with tracing.
func WithMiddleware(wrap func(http.Handler) http.Handler) Option {
	return func(s *Server) { s.wrap = wrap }
}

// New returns a Server that is not yet listening.
func New(cfg *config.Server, logger *slog.Logger, opts ...Option) *Server {
	srv := &Server{
		cfg:       cfg,
		logger:    logger,
		readiness: func(context.Context) error { return nil },
		wrap:      func(h http.Handler) http.Handler { return h },
		routes:    nil,
		ready:     atomic.Bool{},
		readyCh:   make(chan struct{}),
	}

	for _, opt := range opts {
		opt(srv)
	}

	return srv
}

// Ready is closed once the server is accepting connections.
func (s *Server) Ready() <-chan struct{} { return s.readyCh }

// Handler returns the routes: /healthz (the process is up), /readyz (it can
// take traffic) and, when configured, /debug/pprof/.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if !s.ready.Load() || s.readiness(r.Context()) != nil {
			http.Error(w, "not ready", http.StatusServiceUnavailable)

			return
		}

		w.WriteHeader(http.StatusOK)
	})

	for _, r := range s.routes {
		mux.Handle(r.pattern, r.handler)
	}

	if s.cfg.Pprof {
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/cmdline", pprof.Cmdline)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
	}

	return s.wrap(mux)
}

// Run listens on the configured address and serves until ctx is canceled.
func (s *Server) Run(ctx context.Context) error {
	var lc net.ListenConfig

	ln, err := lc.Listen(ctx, "tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("listen on %s: %w", s.cfg.Addr, err)
	}

	return s.Serve(ctx, ln)
}

// Serve serves on ln until ctx is canceled, then stops accepting, lets
// in-flight requests finish for up to the shutdown timeout, and returns.
func (s *Server) Serve(ctx context.Context, listener net.Listener) error {
	httpServer := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: s.cfg.ReadHeaderTimeout,
		ReadTimeout:       s.cfg.ReadTimeout,
		WriteTimeout:      s.cfg.WriteTimeout,
		IdleTimeout:       s.cfg.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(s.logger.Handler(), slog.LevelError),
		// Requests outlive ctx on purpose: Shutdown waits for them.
		BaseContext: func(net.Listener) context.Context { return context.WithoutCancel(ctx) },
	}

	served := make(chan error, 1)

	go func() { served <- httpServer.Serve(listener) }()

	s.ready.Store(true)
	close(s.readyCh)
	s.logger.InfoContext(ctx, "serving", "addr", listener.Addr().String())

	select {
	case err := <-served:
		return fmt.Errorf("serve: %w", err)
	case <-ctx.Done():
	}

	s.ready.Store(false)

	shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.cfg.ShutdownTimeout)
	defer cancel()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("shutdown: %w", err)
	}

	if err := <-served; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return fmt.Errorf("serve: %w", err)
	}

	s.logger.InfoContext(ctx, "stopped")

	return nil
}
