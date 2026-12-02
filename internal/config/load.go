package config

import (
	"errors"
	"fmt"
	"reflect"
	"strings"

	"github.com/go-viper/mapstructure/v2"
	"github.com/spf13/viper"
)

// KeyConfigFile is the viper key that names an explicit config file.
const KeyConfigFile = "config"

// Load builds the Config from v. Highest priority first: values set on v
// (bound command-line flags), environment variables, the config file, Default.
//
// Environment variables are EnvPrefix_ plus the key in upper case with dots
// as underscores, so log.level is read from TEMPLATE_GO_LOG_LEVEL. The config
// file is the one named by the KeyConfigFile key, else AppName.{yaml,json,toml}
// in the working directory or the user's config directory. A missing file is
// fine when none was named.
func Load(v *viper.Viper) (Config, error) {
	v.SetEnvPrefix(EnvPrefix)
	v.SetEnvKeyReplacer(strings.NewReplacer(".", "_"))
	v.AutomaticEnv()

	setDefaults(v, "", reflect.ValueOf(Default()))

	if err := readFile(v); err != nil {
		return Config{}, err
	}

	var cfg Config
	if err := v.Unmarshal(&cfg, viper.DecodeHook(mapstructure.ComposeDecodeHookFunc(
		mapstructure.StringToTimeDurationHookFunc(),
		mapstructure.StringToSliceHookFunc(","),
	))); err != nil {
		return Config{}, fmt.Errorf("decode configuration: %w", err)
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func readFile(conf *viper.Viper) error {
	if file := conf.GetString(KeyConfigFile); file != "" {
		conf.SetConfigFile(file)

		if err := conf.ReadInConfig(); err != nil {
			return fmt.Errorf("read config file: %w", err)
		}

		return nil
	}

	conf.SetConfigName(AppName)
	conf.AddConfigPath(".")
	conf.AddConfigPath("$XDG_CONFIG_HOME/" + AppName)
	conf.AddConfigPath("$HOME/.config/" + AppName)

	var notFound viper.ConfigFileNotFoundError
	if err := conf.ReadInConfig(); err != nil && !errors.As(err, &notFound) {
		return fmt.Errorf("read config file: %w", err)
	}

	return nil
}

// setDefaults registers every leaf of the struct as a viper default under its
// dotted mapstructure key. Viper only reads environment variables for keys it
// knows, so this is also what makes the whole struct overridable from the
// environment.
func setDefaults(v *viper.Viper, prefix string, val reflect.Value) {
	for i := range val.NumField() {
		field := val.Type().Field(i)
		key := prefix + field.Tag.Get("mapstructure")

		if field.Type.Kind() == reflect.Struct {
			setDefaults(v, key+".", val.Field(i))

			continue
		}

		v.SetDefault(key, val.Field(i).Interface())
	}
}
