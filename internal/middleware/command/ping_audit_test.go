package command

import (
	"context"
	"log/slog"
	"testing"

	"github.com/maybeizen/astra/internal/framework/commands"
)

func TestPingAudit(t *testing.T) {
	t.Parallel()

	reg := PingAudit()
	if err := reg.Validate(); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
	if err := reg.Handler.Validate(&commands.Context{
		Context: context.Background(),
		Logger:  slog.Default(),
	}); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}
}
