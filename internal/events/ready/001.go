// Package ready contains numbered handlers for Disgo's Ready gateway event.
package ready

import (
	"log/slog"

	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/framework/events"
)

// Handler001 runs after higher-priority ready handlers (descending numeric order)
// to record startup readiness completion.
func Handler001() events.Handler[*disgoevents.Ready] {
	return events.Handler[*disgoevents.Ready]{
		Name:  "ready_001_complete",
		Event: events.EventReady,
		Order: 1,
		Config: events.Config{
			Enabled:     true,
			ErrorPolicy: events.ErrorPolicyContinue,
		},
		Execute: func(ctx *events.Context[*disgoevents.Ready]) error {
			ctx.Logger.InfoContext(ctx.Context, "ready pipeline completed", slog.Int("order", ctx.Order))
			return nil
		},
	}
}
