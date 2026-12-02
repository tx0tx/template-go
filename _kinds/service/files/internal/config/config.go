// Package config holds the program's typed configuration and loads it from
// defaults, an optional file, environment variables and command-line flags.
package config

import (
	"errors"
	"fmt"
	"slices"
	"time"
)

// Names the program is known by. The environment variable prefix is the upper
// snake case of AppName, and the config file is AppName plus an extension.
const (
	AppName   = "template-go"
	EnvPrefix = "TEMPLATE_GO"
)

// Defaults for the HTTP server. Every timeout is set: a server with none is open to slow clients.
const (
	defaultReadHeaderTimeout = 5 * time.Second
	defaultReadTimeout       = 15 * time.Second
	defaultWriteTimeout      = 60 * time.Second // pprof's 30 second CPU profile needs more than 30
	defaultIdleTimeout       = 60 * time.Second
	defaultShutdownTimeout   = 15 * time.Second
)

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid configuration")

// Config is the whole configuration. Commands receive a Config; they never
// read viper themselves.
type Config struct {
	Log       Log       `mapstructure:"log"`
	Server    Server    `mapstructure:"server"`
	Telemetry Telemetry `mapstructure:"telemetry"`
}

// Log configures the logger.
type Log struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// Server configures the HTTP server. Every timeout must be set: a server with
// none is open to slow clients.
type Server struct {
	Addr              string        `mapstructure:"addr"`
	ReadHeaderTimeout time.Duration `mapstructure:"read_header_timeout"`
	ReadTimeout       time.Duration `mapstructure:"read_timeout"`
	WriteTimeout      time.Duration `mapstructure:"write_timeout"`
	IdleTimeout       time.Duration `mapstructure:"idle_timeout"`
	ShutdownTimeout   time.Duration `mapstructure:"shutdown_timeout"`
	Pprof             bool          `mapstructure:"pprof"` // serve /debug/pprof; off by default
}

// Telemetry configures OpenTelemetry export. With no Endpoint nothing is exported.
type Telemetry struct {
	Endpoint    string `mapstructure:"endpoint"` // OTLP/HTTP host:port of a collector; empty turns telemetry off
	Insecure    bool   `mapstructure:"insecure"` // plain HTTP to the collector
	ServiceName string `mapstructure:"service_name"`
}

// Default returns the configuration used when nothing overrides it.
func Default() Config {
	return Config{
		Log: Log{Level: "info", Format: "json"},
		Server: Server{
			Addr:              ":8080",
			ReadHeaderTimeout: defaultReadHeaderTimeout,
			ReadTimeout:       defaultReadTimeout,
			WriteTimeout:      defaultWriteTimeout,
			IdleTimeout:       defaultIdleTimeout,
			ShutdownTimeout:   defaultShutdownTimeout,
			Pprof:             false,
		},
		Telemetry: Telemetry{Endpoint: "", Insecure: false, ServiceName: AppName},
	}
}

// Validate reports the first problem with c.
func (c *Config) Validate() error {
	checks := []struct {
		ok   bool
		what string
	}{
		{
			slices.Contains([]string{"debug", "info", "warn", "error"}, c.Log.Level),
			fmt.Sprintf("log.level %q must be debug, info, warn or error", c.Log.Level),
		},
		{slices.Contains([]string{"text", "json"}, c.Log.Format), fmt.Sprintf("log.format %q must be text or json", c.Log.Format)},
		{c.Server.Addr != "", "server.addr must not be empty"},
		{c.Server.ReadHeaderTimeout > 0, "server.read_header_timeout must be positive"},
		{c.Server.ReadTimeout > 0, "server.read_timeout must be positive"},
		{c.Server.WriteTimeout > 0, "server.write_timeout must be positive"},
		{c.Server.IdleTimeout > 0, "server.idle_timeout must be positive"},
		{c.Server.ShutdownTimeout > 0, "server.shutdown_timeout must be positive"},
		{c.Telemetry.ServiceName != "", "telemetry.service_name must not be empty"},
	}

	for _, check := range checks {
		if !check.ok {
			return fmt.Errorf("%w: %s", ErrInvalid, check.what)
		}
	}

	return nil
}
