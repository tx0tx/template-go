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

	if err := config.Default().Validate(); err != nil {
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
		{name: "negative max length", mutate: func(c *config.Config) { c.Slug.MaxLength = -1 }},
		{name: "negative timeout", mutate: func(c *config.Config) { c.Slug.Timeout = -time.Second }},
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

func writeFile(t *testing.T, name, body string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

func TestLoadDefaults(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Chdir(t.TempDir())

	got, err := config.Load(viper.New())
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	want := config.Default()
	if got.Log != want.Log || got.Slug.MaxLength != want.Slug.MaxLength || got.Slug.Timeout != want.Slug.Timeout {
		t.Errorf("Load() = %+v, want defaults %+v", got, want)
	}
}

func TestLoadFileThenEnvThenOverride(t *testing.T) {
	file := writeFile(t, "c.yaml", "log:\n  level: warn\nslug:\n  max_length: 5\n  stop_words: [a, the]\n  timeout: 90s\n")

	v := viper.New()
	v.Set(config.KeyConfigFile, file)

	got, err := config.Load(v)
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	if got.Log.Level != "warn" || got.Slug.MaxLength != 5 || got.Slug.Timeout != 90*time.Second || len(got.Slug.StopWords) != 2 {
		t.Fatalf("file values not applied: %+v", got)
	}

	t.Setenv(config.EnvPrefix+"_LOG_LEVEL", "error")
	t.Setenv(config.EnvPrefix+"_SLUG_STOP_WORDS", "x,y,z")

	v = viper.New()
	v.Set(config.KeyConfigFile, file)

	got, err = config.Load(v)
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	if got.Log.Level != "error" || got.Slug.MaxLength != 5 || len(got.Slug.StopWords) != 3 {
		t.Errorf("env should beat file and keep the rest: %+v", got)
	}

	v = viper.New()
	v.Set(config.KeyConfigFile, file)
	v.Set("log.level", "debug")

	got, err = config.Load(v)
	if err != nil {
		t.Fatalf("Load() = %v", err)
	}

	if got.Log.Level != "debug" {
		t.Errorf("an explicit value should beat env: %+v", got)
	}
}

func TestLoadErrors(t *testing.T) {
	t.Run("missing named file", func(t *testing.T) { //nolint:paralleltest // shares the serial parent environment
		v := viper.New()
		v.Set(config.KeyConfigFile, filepath.Join(t.TempDir(), "absent.yaml"))

		if _, err := config.Load(v); err == nil {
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
		t.Setenv(config.EnvPrefix+"_SLUG_TIMEOUT", "soon")

		if _, err := config.Load(viper.New()); err == nil {
			t.Error("Load() accepted a malformed duration")
		}
	})
}
