package category

import (
	"context"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
)

func TestGeneralContextGuard(t *testing.T) {
	t.Parallel()

	reg := GeneralContextGuard()
	if err := reg.Validate(); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}

	if err := reg.Handler.Validate(&commands.Context{Context: context.Background()}); !apperr.IsCategory(err, apperr.CategoryValidation) {
		t.Fatalf("expected validation rejection for zero user ID, got %v", err)
	}

	if err := reg.Handler.Validate(&commands.Context{
		Context: context.Background(),
		User:    discord.User{ID: snowflake.ID(42)},
	}); err != nil {
		t.Fatalf("expected pass for valid user ID, got %v", err)
	}
}
