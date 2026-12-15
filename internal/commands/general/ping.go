// Package general contains general-purpose informational and diagnostic commands.
package general

import (
	"github.com/disgoorg/disgo/discord"

	"github.com/maybeizen/astra/internal/framework/commands"
)

// Ping returns the /ping demonstration command definition.
func Ping() commands.Command {
	return commands.Command{
		Name:        "ping",
		Description: "Check Astra's responsiveness.",
		Category:    commands.CategoryGeneral,
		Data: discord.SlashCommandCreate{
			Name:        "ping",
			Description: "Check Astra's responsiveness.",
		},
		Config: commands.Config{
			Enabled:    true,
			Ephemeral:  true,
			Middleware: []string{"command.ping_audit"},
		},
		Execute: executePing,
	}
}

func executePing(ctx *commands.Context) error {
	return ctx.Responder.Reply(ctx.Context, "Pong! Astra is online and responsive.", ctx.Command.Config.Ephemeral)
}
