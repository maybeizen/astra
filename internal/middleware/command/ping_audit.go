// Package command contains command-scoped pre-execution middleware validators.
package command

import (
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
)

// PingAudit records a structured pre-execution debug log for the /ping command.
func PingAudit() middleware.Registration {
	return middleware.Registration{
		ID:       "command.ping_audit",
		Scope:    middleware.ScopeCommand,
		Priority: 10,
		Handler: middleware.Func{
			MiddlewareName: "command.ping_audit",
			Fn: func(ctx *commands.Context) error {
				if ctx.Logger != nil {
					ctx.Logger.DebugContext(ctx.Context, "ping command pre-execution check passed")
				}
				return nil
			},
		},
	}
}
