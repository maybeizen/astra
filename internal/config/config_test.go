package config

import (
	"bytes"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
)

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(key string) (string, bool) {
		v, ok := m[key]
		return v, ok
	}
}

func TestSecretRedaction(t *testing.T) {
	t.Parallel()

	s := Secret("super-secret-token")
	if s.String() != "[REDACTED]" {
		t.Fatalf("String() = %q, want [REDACTED]", s.String())
	}
	if s.GoString() != "[REDACTED]" {
		t.Fatalf("GoString() = %q, want [REDACTED]", s.GoString())
	}
	if got := fmt.Sprintf("%s %#v", s, s); strings.Contains(got, "super-secret") {
		t.Fatalf("formatted secret leaked value: %q", got)
	}
	if s.Value() != "super-secret-token" {
		t.Fatalf("Value() mismatch")
	}

	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, nil))
	logger.Info("check", slog.Any("token", s))
	if strings.Contains(buf.String(), "super-secret") {
		t.Fatalf("slog output leaked secret: %q", buf.String())
	}
	if !strings.Contains(buf.String(), "[REDACTED]") {
		t.Fatalf("slog output missing [REDACTED]: %q", buf.String())
	}
	if !Secret("   ").IsEmpty() {
		t.Fatalf("whitespace secret should be empty")
	}
}

func TestLoadPrecedenceAndDefaults(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	content := strings.Join([]string{
		"# Comment line",
		"",
		`DISCORD_TOKEN="dotenv-token"`,
		"DISCORD_APPLICATION_ID=123456789012345678",
		"export DISCORD_DEV_GUILD_ID='987654321098765432'",
		"ASTRA_ENV=production",
		"ASTRA_LOG_LEVEL=warn",
		"ASTRA_LOG_FORMAT=json",
		"ASTRA_SHUTDOWN_TIMEOUT=20s",
		"ASTRA_COMMAND_TIMEOUT=45s",
		"ASTRA_EVENT_TIMEOUT=10s",
	}, "\n")
	if err := os.WriteFile(envPath, []byte(content), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}

	// Environment variable overrides .env.
	env := map[string]string{
		"DISCORD_TOKEN": "env-override-token",
		"ASTRA_ENV":     "development",
	}

	cfg, err := Load(
		WithDotEnvPath(envPath),
		WithLookupEnv(mapLookup(env)),
		nil,
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}

	if cfg.DiscordToken.Value() != "env-override-token" {
		t.Fatalf("DiscordToken = %q, want env-override-token", cfg.DiscordToken.Value())
	}
	if cfg.DiscordApplicationID != snowflake.ID(123456789012345678) {
		t.Fatalf("DiscordApplicationID = %v", cfg.DiscordApplicationID)
	}
	if cfg.DiscordDevGuildID != snowflake.ID(987654321098765432) {
		t.Fatalf("DiscordDevGuildID = %v", cfg.DiscordDevGuildID)
	}
	if cfg.Environment != EnvDevelopment {
		t.Fatalf("Environment = %q, want development", cfg.Environment)
	}
	if cfg.LogLevel != LogLevelWarn {
		t.Fatalf("LogLevel = %q, want warn", cfg.LogLevel)
	}
	if cfg.LogFormat != LogFormatJSON {
		t.Fatalf("LogFormat = %q, want json", cfg.LogFormat)
	}
	if cfg.ShutdownTimeout != 20*time.Second || cfg.CommandTimeout != 45*time.Second || cfg.EventTimeout != 10*time.Second {
		t.Fatalf("unexpected timeouts: %+v", cfg)
	}
}

func TestLoadWithoutDotEnvAndMissingFile(t *testing.T) {
	t.Parallel()

	env := map[string]string{
		"DISCORD_TOKEN":          "token",
		"DISCORD_APPLICATION_ID": "12345",
	}

	cfg, err := Load(
		WithDotEnvPath(filepath.Join(t.TempDir(), "missing.env")),
		WithLookupEnv(mapLookup(env)),
	)
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.Environment != DefaultEnvironment || cfg.LogLevel != DefaultLogLevel || cfg.LogFormat != DefaultLogFormat {
		t.Fatalf("defaults not applied: %+v", cfg)
	}

	cfg2, err := Load(WithSkipDotEnv(true), WithLookupEnv(mapLookup(env)))
	if err != nil {
		t.Fatalf("Load(SkipDotEnv) unexpected error: %v", err)
	}
	if cfg2.ShutdownTimeout != DefaultShutdownTimeout {
		t.Fatalf("ShutdownTimeout = %v, want %v", cfg2.ShutdownTimeout, DefaultShutdownTimeout)
	}
}

func TestLoadValidationErrors(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		env  map[string]string
	}{
		{
			name: "missing required fields",
			env:  map[string]string{},
		},
		{
			name: "invalid app id",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "not-a-snowflake",
			},
		},
		{
			name: "invalid dev guild id",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "123",
				"DISCORD_DEV_GUILD_ID":   "bad",
			},
		},
		{
			name: "invalid shutdown timeout",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "123",
				"ASTRA_SHUTDOWN_TIMEOUT": "nope",
			},
		},
		{
			name: "invalid command timeout",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "123",
				"ASTRA_COMMAND_TIMEOUT":  "nope",
			},
		},
		{
			name: "invalid event timeout",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "123",
				"ASTRA_EVENT_TIMEOUT":    "nope",
			},
		},
		{
			name: "invalid enums and non-positive durations",
			env: map[string]string{
				"DISCORD_TOKEN":          "tok",
				"DISCORD_APPLICATION_ID": "123",
				"ASTRA_ENV":              "staging",
				"ASTRA_LOG_LEVEL":        "trace",
				"ASTRA_LOG_FORMAT":       "xml",
				"ASTRA_SHUTDOWN_TIMEOUT": "0s",
				"ASTRA_COMMAND_TIMEOUT":  "-1s",
				"ASTRA_EVENT_TIMEOUT":    "-5s",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, err := Load(WithSkipDotEnv(true), WithLookupEnv(mapLookup(tc.env)))
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if !apperr.IsCategory(err, apperr.CategoryConfig) {
				t.Fatalf("expected config error category, got %v", apperr.CategoryOf(err))
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, errors.New("read failed")
}

func TestDotEnvErrors(t *testing.T) {
	t.Parallel()

	// Directory path causes open/read error.
	_, err := Load(WithDotEnvPath(t.TempDir()), WithLookupEnv(mapLookup(nil)))
	if err == nil {
		t.Fatalf("expected error reading directory as .env")
	}

	// Unreadable file error when path is invalid permissions or nonexistent parent?
	// Test unreadable path via chmod 0000 on a file only if not root; instead test open error with NUL byte in path.
	_, err = loadDotEnvFile("bad\x00path")
	if err == nil {
		t.Fatalf("expected open error for invalid path")
	}

	if _, err := ParseDotEnv(strings.NewReader("NO_EQUALS_SIGN\n")); err == nil {
		t.Fatalf("expected missing '=' error")
	}
	if _, err := ParseDotEnv(strings.NewReader("=value\n")); err == nil {
		t.Fatalf("expected empty key error")
	}
	if _, err := ParseDotEnv(strings.NewReader("BAD=\"\\x\"\n")); err == nil {
		t.Fatalf("expected invalid quoted string error")
	}
	if _, err := ParseDotEnv(failingReader{}); err == nil {
		t.Fatalf("expected scanner error")
	}
}
