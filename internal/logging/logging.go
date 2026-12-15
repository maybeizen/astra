// Package logging provides structured log/slog logger construction and contextual helpers.
package logging

import (
	"io"
	"log/slog"
	"os"
	"time"

	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/config"
)

// New builds a structured *slog.Logger configured from application Config.
// If w is nil, os.Stdout is used.
func New(cfg config.Config, w io.Writer) *slog.Logger {
	if w == nil {
		w = os.Stdout
	}

	opts := &slog.HandlerOptions{
		Level:     parseLevel(cfg.LogLevel),
		AddSource: cfg.Environment == config.EnvDevelopment,
	}

	var handler slog.Handler
	if cfg.LogFormat == config.LogFormatJSON {
		handler = slog.NewJSONHandler(w, opts)
	} else {
		handler = slog.NewTextHandler(w, opts)
	}

	return slog.New(handler).With(
		slog.String("app", "astra"),
		slog.String("env", string(cfg.Environment)),
	)
}

func parseLevel(level config.LogLevel) slog.Level {
	switch level {
	case config.LogLevelDebug:
		return slog.LevelDebug
	case config.LogLevelWarn:
		return slog.LevelWarn
	case config.LogLevelError:
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// WithComponent returns a child logger tagged with a component name.
func WithComponent(logger *slog.Logger, component string) *slog.Logger {
	return logger.With(slog.String("component", component))
}

// WithModule returns a child logger tagged with a module identifier.
func WithModule(logger *slog.Logger, module string) *slog.Logger {
	return logger.With(slog.String("module", module))
}

// WithCommand returns a child logger tagged with command metadata.
func WithCommand(logger *slog.Logger, command string) *slog.Logger {
	return logger.With(slog.String("command", command))
}

// WithEvent returns a child logger tagged with event and handler metadata.
func WithEvent(logger *slog.Logger, eventName, handlerName string) *slog.Logger {
	return logger.With(
		slog.String("event", eventName),
		slog.String("handler", handlerName),
	)
}

// WithInteraction returns a child logger tagged with Discord interaction identifiers.
func WithInteraction(logger *slog.Logger, interactionID, guildID, channelID snowflake.ID) *slog.Logger {
	args := []any{slog.String("interaction_id", interactionID.String())}
	if guildID != 0 {
		args = append(args, slog.String("guild_id", guildID.String()))
	}
	if channelID != 0 {
		args = append(args, slog.String("channel_id", channelID.String()))
	}
	return logger.With(args...)
}

// ErrorAttrs returns standard structured attributes for a failed operation.
func ErrorAttrs(err error, duration time.Duration) []any {
	return []any{
		slog.String("error_category", string(apperr.CategoryOf(err))),
		slog.Duration("duration", duration),
		slog.Any("error", err),
	}
}
