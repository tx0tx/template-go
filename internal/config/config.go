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

// ErrInvalid wraps every validation failure.
var ErrInvalid = errors.New("invalid configuration")

// Config is the whole configuration. Commands receive a Config; they never
// read viper themselves.
type Config struct {
	Log  Log  `mapstructure:"log"`
	Slug Slug `mapstructure:"slug"`
}

// Log configures the logger.
type Log struct {
	Level  string `mapstructure:"level"`
	Format string `mapstructure:"format"`
}

// Slug configures the slug command.
type Slug struct {
	MaxLength int           `mapstructure:"max_length"`
	StopWords []string      `mapstructure:"stop_words"`
	Timeout   time.Duration `mapstructure:"timeout"` // zero means no limit
}

// Default returns the configuration used when nothing overrides it.
func Default() Config {
	return Config{
		Log:  Log{Level: "info", Format: "text"},
		Slug: Slug{MaxLength: 0, StopWords: []string{}, Timeout: 0},
	}
}

// logLevels and logFormats are the accepted values.
func logLevels() []string  { return []string{"debug", "info", "warn", "error"} }
func logFormats() []string { return []string{"text", "json"} }

// Validate reports the first problem with c.
func (c Config) Validate() error {
	switch {
	case !slices.Contains(logLevels(), c.Log.Level):
		return fmt.Errorf("%w: log.level %q must be one of %v", ErrInvalid, c.Log.Level, logLevels())
	case !slices.Contains(logFormats(), c.Log.Format):
		return fmt.Errorf("%w: log.format %q must be one of %v", ErrInvalid, c.Log.Format, logFormats())
	case c.Slug.MaxLength < 0:
		return fmt.Errorf("%w: slug.max_length %d must not be negative", ErrInvalid, c.Slug.MaxLength)
	case c.Slug.Timeout < 0:
		return fmt.Errorf("%w: slug.timeout %s must not be negative", ErrInvalid, c.Slug.Timeout)
	}

	return nil
}
