package ready

import (
	"context"
	"log/slog"
	"testing"

	"github.com/disgoorg/disgo/discord"
	disgoevents "github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/framework/events"
)

func TestHandler002(t *testing.T) {
	t.Parallel()

	h := Handler002()
	if h.Order != 2 || h.Event != events.EventReady {
		t.Fatalf("unexpected handler metadata: %+v", h)
	}
	err := h.Execute(&events.Context[*disgoevents.Ready]{
		Context: context.Background(),
		Event: &disgoevents.Ready{
			EventReady: gateway.EventReady{
				User: discord.OAuth2User{Username: "Astra"},
			},
		},
		Name:    h.Name,
		EventID: h.Event,
		Order:   h.Order,
		Logger:  slog.Default(),
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
}
