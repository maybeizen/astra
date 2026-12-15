// Package category contains category-scoped pre-execution middleware validators.
package category

import (
	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
	"github.com/maybeizen/astra/internal/framework/middleware"
)

// GeneralContextGuard verifies that general category commands have a valid invoking user.
func GeneralContextGuard() middleware.Registration {
	return middleware.Registration{
		ID:       "category.general_context_guard",
		Scope:    middleware.ScopeCategory,
		Category: commands.CategoryGeneral,
		Priority: 50,
		Handler: middleware.Func{
			MiddlewareName: "category.general_context_guard",
			Fn: func(ctx *commands.Context) error {
				if ctx.User.ID == 0 {
					return apperr.NewUser(apperr.CategoryValidation, "Unable to identify the invoking user.")
				}
				return nil
			},
		},
	}
}
