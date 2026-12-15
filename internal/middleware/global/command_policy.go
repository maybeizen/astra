// Package global contains global-scoped pre-execution middleware validators.
package global

import (
	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
)

// CommandPolicy enforces mandatory global command availability and guild-only policies.
func CommandPolicy() middleware.Registration {
	return middleware.Registration{
		ID:        "global.command_policy",
		Scope:     middleware.ScopeGlobal,
		Priority:  100,
		Mandatory: true,
		Handler: middleware.Func{
			MiddlewareName: "global.command_policy",
			Fn: func(ctx *commands.Context) error {
				if !ctx.Command.Config.Enabled {
					return apperr.NewUser(apperr.CategoryUser, "This command is currently disabled.")
				}
				if ctx.Command.Config.GuildOnly && !ctx.InGuild() {
					return apperr.NewUser(apperr.CategoryPermission, "This command can only be used inside a server.")
				}
				return nil
			},
		},
	}
}
