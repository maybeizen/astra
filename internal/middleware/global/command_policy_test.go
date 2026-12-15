package global

import (
	"context"
	"testing"

	"github.com/disgoorg/snowflake/v2"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
)

func TestCommandPolicy(t *testing.T) {
	t.Parallel()

	reg := CommandPolicy()
	if err := reg.Validate(); err != nil {
		t.Fatalf("Validate() error: %v", err)
	}

	// Disabled command rejected.
	err := reg.Handler.Validate(&commands.Context{
		Context: context.Background(),
		Command: commands.Command{Config: commands.Config{Enabled: false}},
	})
	if !apperr.IsCategory(err, apperr.CategoryUser) {
		t.Fatalf("expected user rejection for disabled command, got %v", err)
	}

	// GuildOnly command in DM rejected.
	err = reg.Handler.Validate(&commands.Context{
		Context: context.Background(),
		Command: commands.Command{Config: commands.Config{Enabled: true, GuildOnly: true}},
	})
	if !apperr.IsCategory(err, apperr.CategoryPermission) {
		t.Fatalf("expected permission rejection for guild-only in DM, got %v", err)
	}

	// Enabled command in guild passes.
	guildID := snowflake.ID(123)
	err = reg.Handler.Validate(&commands.Context{
		Context: context.Background(),
		GuildID: &guildID,
		Command: commands.Command{Config: commands.Config{Enabled: true, GuildOnly: true}},
	})
	if err != nil {
		t.Fatalf("expected pass, got %v", err)
	}
}
