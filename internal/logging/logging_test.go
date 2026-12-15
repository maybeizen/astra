package logging

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/config"
)

func TestNewLoggerFormatsAndLevels(t *testing.T) {
	t.Parallel()

	// Default nil writer does not panic.
	_ = New(config.Config{Environment: config.EnvProduction, LogLevel: config.LogLevelInfo, LogFormat: config.LogFormatText}, nil)

	var textBuf bytes.Buffer
	textLogger := New(config.Config{
		Environment: config.EnvDevelopment,
		LogLevel:    config.LogLevelDebug,
		LogFormat:   config.LogFormatText,
	}, &textBuf)
	textLogger.Debug("debug msg")
	if !strings.Contains(textBuf.String(), "debug msg") || !strings.Contains(textBuf.String(), "app=astra") {
		t.Fatalf("unexpected text log: %q", textBuf.String())
	}

	var jsonBuf bytes.Buffer
	jsonLogger := New(config.Config{
		Environment: config.EnvProduction,
		LogLevel:    config.LogLevelWarn,
		LogFormat:   config.LogFormatJSON,
	}, &jsonBuf)
	jsonLogger.Info("suppressed")
	jsonLogger.Warn("warn msg")
	var parsed map[string]any
	if err := json.Unmarshal(jsonBuf.Bytes(), &parsed); err != nil {
		t.Fatalf("unmarshal json log: %v (raw=%q)", err, jsonBuf.String())
	}
	if parsed["msg"] != "warn msg" || parsed["env"] != "production" {
		t.Fatalf("unexpected json fields: %+v", parsed)
	}

	if parseLevel(config.LogLevelError) != slog.LevelError {
		t.Fatalf("expected LevelError")
	}
	if parseLevel(config.LogLevelInfo) != slog.LevelInfo {
		t.Fatalf("expected LevelInfo")
	}
}

func TestContextualHelpers(t *testing.T) {
	t.Parallel()

	var buf bytes.Buffer
	base := New(config.Config{
		Environment: config.EnvTest,
		LogLevel:    config.LogLevelDebug,
		LogFormat:   config.LogFormatText,
	}, &buf)

	logger := WithComponent(base, "router")
	logger = WithModule(logger, "core")
	logger = WithCommand(logger, "ping")
	logger = WithEvent(logger, "ready", "ready_001")
	logger = WithInteraction(logger, snowflake.ID(10), snowflake.ID(20), snowflake.ID(30))

	err := apperr.Wrap(apperr.CategoryExternalAPI, "rate limited", errors.New("429"))
	logger.Error("failed", ErrorAttrs(err, 25*time.Millisecond)...)

	out := buf.String()
	for _, needle := range []string{
		"component=router",
		"module=core",
		"command=ping",
		"event=ready",
		"handler=ready_001",
		"interaction_id=10",
		"guild_id=20",
		"channel_id=30",
		"error_category=external_api",
	} {
		if !strings.Contains(out, needle) {
			t.Fatalf("log output missing %q: %s", needle, out)
		}
	}
}
