// Package config provides strongly typed application-level configuration loaded from
// environment variables and optional local .env files.
//
// Application configuration is intentionally separate from future per-guild persistent
// configuration and programmatic command configuration.
package config

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
)

// Default configuration values.
const (
	DefaultEnvironment     Environment   = EnvDevelopment
	DefaultLogLevel        LogLevel      = LogLevelInfo
	DefaultLogFormat       LogFormat     = LogFormatText
	DefaultShutdownTimeout time.Duration = 15 * time.Second
	DefaultCommandTimeout  time.Duration = 30 * time.Second
	DefaultEventTimeout    time.Duration = 30 * time.Second
	DefaultDotEnvPath      string        = ".env"
)

// Environment represents the runtime environment of Astra.
type Environment string

const (
	// EnvDevelopment is used for local development.
	EnvDevelopment Environment = "development"
	// EnvProduction is used for production deployments.
	EnvProduction Environment = "production"
	// EnvTest is used for automated test runs.
	EnvTest Environment = "test"
)

// LogLevel represents supported structured logging levels.
type LogLevel string

const (
	// LogLevelDebug enables verbose debug logs.
	LogLevelDebug LogLevel = "debug"
	// LogLevelInfo enables informational logs.
	LogLevelInfo LogLevel = "info"
	// LogLevelWarn enables warning logs.
	LogLevelWarn LogLevel = "warn"
	// LogLevelError enables error logs only.
	LogLevelError LogLevel = "error"
)

// LogFormat represents supported structured logging output formats.
type LogFormat string

const (
	// LogFormatText outputs human-readable key=value logs.
	LogFormatText LogFormat = "text"
	// LogFormatJSON outputs JSON-encoded structured logs.
	LogFormatJSON LogFormat = "json"
)

// Secret wraps a sensitive credential string and redacts it in String, GoString, and slog output.
type Secret string

// String returns a redacted placeholder so credentials are never accidentally formatted.
func (Secret) String() string {
	return "[REDACTED]"
}

// GoString returns a redacted placeholder for %#v formatting.
func (Secret) GoString() string {
	return "[REDACTED]"
}

// LogValue ensures log/slog always logs a redacted placeholder.
func (Secret) LogValue() slog.Value {
	return slog.StringValue("[REDACTED]")
}

// Value returns the raw secret value. Callers must avoid logging or exposing this value.
func (s Secret) Value() string {
	return string(s)
}

// IsEmpty reports whether the secret has no non-whitespace content.
func (s Secret) IsEmpty() bool {
	return strings.TrimSpace(string(s)) == ""
}

// Config holds strongly typed, validated application-level configuration.
type Config struct {
	DiscordToken         Secret
	DiscordApplicationID snowflake.ID
	DiscordDevGuildID    snowflake.ID
	Environment          Environment
	LogLevel             LogLevel
	LogFormat            LogFormat
	ShutdownTimeout      time.Duration
	CommandTimeout       time.Duration
	EventTimeout         time.Duration
}

// LoadOptions configures how Config is loaded, enabling deterministic tests without
// mutating process-wide environment variables.
type LoadOptions struct {
	LookupEnv  func(key string) (string, bool)
	DotEnvPath string
	SkipDotEnv bool
}

// LoadOption mutates LoadOptions.
type LoadOption func(*LoadOptions)

// WithLookupEnv injects a custom environment lookup function.
func WithLookupEnv(fn func(key string) (string, bool)) LoadOption {
	return func(o *LoadOptions) {
		o.LookupEnv = fn
	}
}

// WithDotEnvPath sets the path to the optional .env file.
func WithDotEnvPath(path string) LoadOption {
	return func(o *LoadOptions) {
		o.DotEnvPath = path
	}
}

// WithSkipDotEnv disables loading any .env file.
func WithSkipDotEnv(skip bool) LoadOption {
	return func(o *LoadOptions) {
		o.SkipDotEnv = skip
	}
}

// Load reads configuration from environment variables with fallback to an optional .env file,
// then validates the resulting Config. Environment variables always override .env values.
func Load(opts ...LoadOption) (Config, error) {
	options := LoadOptions{
		LookupEnv:  os.LookupEnv,
		DotEnvPath: DefaultDotEnvPath,
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&options)
		}
	}

	dotEnvValues := map[string]string{}
	if !options.SkipDotEnv && options.DotEnvPath != "" {
		parsed, err := loadDotEnvFile(options.DotEnvPath)
		if err != nil {
			return Config{}, err
		}
		dotEnvValues = parsed
	}

	get := func(key string) (string, bool) {
		if val, ok := options.LookupEnv(key); ok {
			return val, true
		}
		val, ok := dotEnvValues[key]
		return val, ok
	}

	cfg := Config{
		Environment:     DefaultEnvironment,
		LogLevel:        DefaultLogLevel,
		LogFormat:       DefaultLogFormat,
		ShutdownTimeout: DefaultShutdownTimeout,
		CommandTimeout:  DefaultCommandTimeout,
		EventTimeout:    DefaultEventTimeout,
	}

	if v, ok := get("DISCORD_TOKEN"); ok {
		cfg.DiscordToken = Secret(strings.TrimSpace(v))
	}

	if v, ok := get("DISCORD_APPLICATION_ID"); ok && strings.TrimSpace(v) != "" {
		id, err := snowflake.Parse(strings.TrimSpace(v))
		if err != nil {
			return Config{}, apperr.Wrap(apperr.CategoryConfig, "invalid DISCORD_APPLICATION_ID", err)
		}
		cfg.DiscordApplicationID = id
	}

	if v, ok := get("DISCORD_DEV_GUILD_ID"); ok && strings.TrimSpace(v) != "" {
		id, err := snowflake.Parse(strings.TrimSpace(v))
		if err != nil {
			return Config{}, apperr.Wrap(apperr.CategoryConfig, "invalid DISCORD_DEV_GUILD_ID", err)
		}
		cfg.DiscordDevGuildID = id
	}

	if v, ok := get("ASTRA_ENV"); ok && strings.TrimSpace(v) != "" {
		cfg.Environment = Environment(strings.ToLower(strings.TrimSpace(v)))
	}

	if v, ok := get("ASTRA_LOG_LEVEL"); ok && strings.TrimSpace(v) != "" {
		cfg.LogLevel = LogLevel(strings.ToLower(strings.TrimSpace(v)))
	}

	if v, ok := get("ASTRA_LOG_FORMAT"); ok && strings.TrimSpace(v) != "" {
		cfg.LogFormat = LogFormat(strings.ToLower(strings.TrimSpace(v)))
	}

	if err := parseDurationField(get, "ASTRA_SHUTDOWN_TIMEOUT", &cfg.ShutdownTimeout); err != nil {
		return Config{}, err
	}
	if err := parseDurationField(get, "ASTRA_COMMAND_TIMEOUT", &cfg.CommandTimeout); err != nil {
		return Config{}, err
	}
	if err := parseDurationField(get, "ASTRA_EVENT_TIMEOUT", &cfg.EventTimeout); err != nil {
		return Config{}, err
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}

	return cfg, nil
}

func parseDurationField(get func(string) (string, bool), key string, dst *time.Duration) error {
	v, ok := get(key)
	if !ok || strings.TrimSpace(v) == "" {
		return nil
	}
	d, err := time.ParseDuration(strings.TrimSpace(v))
	if err != nil {
		return apperr.Wrap(apperr.CategoryConfig, fmt.Sprintf("invalid %s", key), err)
	}
	*dst = d
	return nil
}

// Validate checks all required fields, enum values, and duration bounds.
func (c Config) Validate() error {
	var errs []error

	if c.DiscordToken.IsEmpty() {
		errs = append(errs, apperr.New(apperr.CategoryConfig, "DISCORD_TOKEN is required"))
	}
	if c.DiscordApplicationID == 0 {
		errs = append(errs, apperr.New(apperr.CategoryConfig, "DISCORD_APPLICATION_ID is required"))
	}

	switch c.Environment {
	case EnvDevelopment, EnvProduction, EnvTest:
	default:
		errs = append(errs, apperr.New(apperr.CategoryConfig, fmt.Sprintf("invalid ASTRA_ENV %q: must be development, production, or test", c.Environment)))
	}

	switch c.LogLevel {
	case LogLevelDebug, LogLevelInfo, LogLevelWarn, LogLevelError:
	default:
		errs = append(errs, apperr.New(apperr.CategoryConfig, fmt.Sprintf("invalid ASTRA_LOG_LEVEL %q: must be debug, info, warn, or error", c.LogLevel)))
	}

	switch c.LogFormat {
	case LogFormatText, LogFormatJSON:
	default:
		errs = append(errs, apperr.New(apperr.CategoryConfig, fmt.Sprintf("invalid ASTRA_LOG_FORMAT %q: must be text or json", c.LogFormat)))
	}

	if c.ShutdownTimeout <= 0 {
		errs = append(errs, apperr.New(apperr.CategoryConfig, "ASTRA_SHUTDOWN_TIMEOUT must be positive"))
	}
	if c.CommandTimeout <= 0 {
		errs = append(errs, apperr.New(apperr.CategoryConfig, "ASTRA_COMMAND_TIMEOUT must be positive"))
	}
	if c.EventTimeout <= 0 {
		errs = append(errs, apperr.New(apperr.CategoryConfig, "ASTRA_EVENT_TIMEOUT must be positive"))
	}

	if len(errs) > 0 {
		return apperr.Wrap(apperr.CategoryConfig, "configuration validation failed", errors.Join(errs...))
	}
	return nil
}

func loadDotEnvFile(path string) (map[string]string, error) {
	file, err := os.Open(path) // #nosec G304 -- path is configured by operator or defaults to .env
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return map[string]string{}, nil
		}
		return nil, apperr.Wrap(apperr.CategoryConfig, fmt.Sprintf("open %s", path), err)
	}
	defer func() { _ = file.Close() }()

	return ParseDotEnv(file)
}

// ParseDotEnv parses a .env formatted reader into a key-value map.
func ParseDotEnv(r io.Reader) (map[string]string, error) {
	values := make(map[string]string)
	scanner := bufio.NewScanner(r)
	lineNum := 0

	for scanner.Scan() {
		lineNum++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		key, rawVal, ok := strings.Cut(line, "=")
		if !ok {
			return nil, apperr.New(apperr.CategoryConfig, fmt.Sprintf("malformed .env line %d: missing '='", lineNum))
		}
		key = strings.TrimSpace(key)
		if key == "" {
			return nil, apperr.New(apperr.CategoryConfig, fmt.Sprintf("malformed .env line %d: empty key", lineNum))
		}
		val, err := parseDotEnvValue(strings.TrimSpace(rawVal))
		if err != nil {
			return nil, apperr.Wrap(apperr.CategoryConfig, fmt.Sprintf("malformed .env line %d", lineNum), err)
		}
		values[key] = val
	}

	if err := scanner.Err(); err != nil {
		return nil, apperr.Wrap(apperr.CategoryConfig, "read .env", err)
	}
	return values, nil
}

func parseDotEnvValue(raw string) (string, error) {
	if len(raw) >= 2 && raw[0] == '"' && raw[len(raw)-1] == '"' {
		return strconv.Unquote(raw)
	}
	if len(raw) >= 2 && raw[0] == '\'' && raw[len(raw)-1] == '\'' {
		return raw[1 : len(raw)-1], nil
	}
	return raw, nil
}
