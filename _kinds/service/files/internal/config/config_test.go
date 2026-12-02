package config_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/spf13/viper"

	"github.com/tx0tx/template-go/internal/config"
)

func TestDefaultIsValid(t *testing.T) {
	t.Parallel()

	cfg := config.Default()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("Default().Validate() = %v", err)
	}
}

func TestValidate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		mutate func(*config.Config)
	}{
		{name: "unknown log level", mutate: func(c *config.Config) { c.Log.Level = "loud" }},
		{name: "unknown log format", mutate: func(c *config.Config) { c.Log.Format = "xml" }},
		{name: "empty address", mutate: func(c *config.Config) { c.Server.Addr = "" }},
		{name: "no read header timeout", mutate: func(c *config.Config) { c.Server.ReadHeaderTimeout = 0 }},
		{name: "no read timeout", mutate: func(c *config.Config) { c.Server.ReadTimeout = 0 }},
		{name: "no write timeout", mutate: func(c *config.Config) { c.Server.WriteTimeout = 0 }},
		{name: "no idle timeout", mutate: func(c *config.Config) { c.Server.IdleTimeout = 0 }},
		{name: "no shutdown timeout", mutate: func(c *config.Config) { c.Server.ShutdownTimeout = -time.Second }},
		{name: "no service name", mutate: func(c *config.Config) { c.Telemetry.ServiceName = "" }},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			cfg := config.Default()
			tt.mutate(&cfg)

			if err := cfg.Validate(); !errors.Is(err, config.ErrInvalid) {
				t.Errorf("Validate() = %v, want ErrInvalid", err)
			}
		})
	}
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())

	got, err := config.Load(viper.New())
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	if want := config.Default(); got != want {
		t.Errorf("Load() = %+v, want defaults %+v", got, want)
	}
}

func TestLoadFileThenEnvThenOverride(t *testing.T) {
	file := filepath.Join(t.TempDir(), "c.yaml")
	if err := os.WriteFile(
		file,
		[]byte("server:\n  addr: ':9000'\n  read_timeout: 90s\ntelemetry:\n  endpoint: collector:4318\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}

	load := func(configure func(*viper.Viper)) config.Config {
		t.Helper()

		vpr := viper.New()
		vpr.Set(config.KeyConfigFile, file)
		configure(vpr)

		cfg, err := config.Load(vpr)
		if err != nil {
			t.Fatalf("Load() = %v", err)
		}

		return cfg
	}

	got := load(func(*viper.Viper) {})
	if got.Server.Addr != ":9000" || got.Server.ReadTimeout != 90*time.Second || got.Telemetry.Endpoint != "collector:4318" {
		t.Fatalf("file values not applied: %+v", got)
	}

	t.Setenv(config.EnvPrefix+"_SERVER_ADDR", ":9100")

	if got = load(func(*viper.Viper) {}); got.Server.Addr != ":9100" || got.Server.ReadTimeout != 90*time.Second {
		t.Errorf("env should beat the file and keep the rest: %+v", got)
	}

	if got = load(func(v *viper.Viper) { v.Set("server.addr", ":9200") }); got.Server.Addr != ":9200" {
		t.Errorf("an explicit value should beat env: %+v", got)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Run("missing named file", func(t *testing.T) { //nolint:paralleltest // shares the serial parent environment
		vpr := viper.New()
		vpr.Set(config.KeyConfigFile, filepath.Join(t.TempDir(), "absent.yaml"))

		if _, err := config.Load(vpr); err == nil {
			t.Error("Load() succeeded for a file that does not exist")
		}
	})

	t.Run("invalid value", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_LOG_FORMAT", "xml")

		if _, err := config.Load(viper.New()); !errors.Is(err, config.ErrInvalid) {
			t.Errorf("Load() = %v, want ErrInvalid", err)
		}
	})

	t.Run("malformed duration", func(t *testing.T) {
		t.Setenv(config.EnvPrefix+"_SERVER_IDLE_TIMEOUT", "soon")

		if _, err := config.Load(viper.New()); err == nil {
			t.Error("Load() accepted a malformed duration")
		}
	})
}
