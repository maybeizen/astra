package ready

import (
	"log/slog"

	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/framework/events"
)

// Handler002 runs before Handler001 (descending numeric order: 002 -> 001)
// to log connected Discord user and guild count on gateway Ready.
func Handler002() events.Handler[*disgoevents.Ready] {
	return events.Handler[*disgoevents.Ready]{
		Name:  "ready_002_announce",
		Event: events.EventReady,
		Order: 2,
		Config: events.Config{
			Enabled:     true,
			ErrorPolicy: events.ErrorPolicyContinue,
		},
		Execute: func(ctx *events.Context[*disgoevents.Ready]) error {
			var username string
			var guildCount int
			if ctx.Event != nil {
				username = ctx.Event.User.Username
				guildCount = len(ctx.Event.Guilds)
			}
			ctx.Logger.InfoContext(
				ctx.Context,
				"discord gateway ready",
				slog.Int("order", ctx.Order),
				slog.String("bot_user", username),
				slog.Int("guilds", guildCount),
			)
			return nil
		},
	}
}
