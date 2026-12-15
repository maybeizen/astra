package ready

import (
	"context"
	"log/slog"
	"testing"

	disgoevents "github.com/disgoorg/disgo/events"

	"github.com/maybeizen/astra/internal/framework/events"
)

func TestHandler001(t *testing.T) {
	t.Parallel()

	h := Handler001()
	if h.Order != 1 || h.Event != events.EventReady {
		t.Fatalf("unexpected handler metadata: %+v", h)
	}
	err := h.Execute(&events.Context[*disgoevents.Ready]{
		Context: context.Background(),
		Event:   &disgoevents.Ready{},
		Name:    h.Name,
		EventID: h.Event,
		Order:   h.Order,
		Logger:  slog.Default(),
	})
	if err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
}
