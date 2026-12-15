package middleware

import (
	"context"
	"slices"
	"testing"

	"github.com/disgoorg/disgo/discord"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
)

func TestMiddlewareRegistryAndOrdering(t *testing.T) {
	t.Parallel()

	reg := NewRegistry()

	// Validation errors.
	invalid := []Registration{
		{Scope: ScopeGlobal, Handler: Func{MiddlewareName: "a"}},
		{ID: "no-handler", Scope: ScopeGlobal},
		{ID: "bad-global-cat", Scope: ScopeGlobal, Category: commands.CategoryGeneral, Handler: Func{MiddlewareName: "a"}},
		{ID: "bad-cat", Scope: ScopeCategory, Category: commands.Category("BAD!"), Handler: Func{MiddlewareName: "a"}},
		{ID: "bad-cmd-cat", Scope: ScopeCommand, Category: commands.CategoryGeneral, Handler: Func{MiddlewareName: "a"}},
		{ID: "bad-scope", Scope: Scope("unknown"), Handler: Func{MiddlewareName: "a"}},
	}
	for i, r := range invalid {
		if err := reg.Register(r); err == nil {
			t.Fatalf("case %d: expected error", i)
		}
	}

	var order []string
	makeMW := func(name string) Middleware {
		return Func{
			MiddlewareName: name,
			Fn: func(*commands.Context) error {
				order = append(order, name)
				return nil
			},
		}
	}

	// Register in scrambled priority order across all three scopes.
	regs := []Registration{
		{ID: "global-low", Scope: ScopeGlobal, Priority: 10, Handler: makeMW("global-low")},
		{ID: "global-high", Scope: ScopeGlobal, Priority: 100, Mandatory: true, Handler: makeMW("global-high")},
		{ID: "cat-low", Scope: ScopeCategory, Category: commands.CategoryGeneral, Priority: 5, Handler: makeMW("cat-low")},
		{ID: "cat-high", Scope: ScopeCategory, Category: commands.CategoryGeneral, Priority: 50, Handler: makeMW("cat-high")},
		{ID: "cmd-a", Scope: ScopeCommand, Priority: 20, Handler: makeMW("cmd-a")},
		{ID: "cmd-b", Scope: ScopeCommand, Priority: 20, Handler: makeMW("cmd-b")},
		{ID: "cmd-high", Scope: ScopeCommand, Priority: 80, Handler: makeMW("cmd-high")},
	}
	for _, r := range regs {
		if err := reg.Register(r); err != nil {
			t.Fatalf("Register(%s) error: %v", r.ID, err)
		}
	}

	// Duplicate ID and duplicate priorities fail.
	if err := reg.Register(Registration{ID: "global-low", Scope: ScopeGlobal, Priority: 1, Handler: makeMW("dup")}); err == nil {
		t.Fatalf("expected duplicate ID error")
	}
	if err := reg.Register(Registration{ID: "global-dup-prio", Scope: ScopeGlobal, Priority: 10, Handler: makeMW("dup")}); err == nil {
		t.Fatalf("expected duplicate global priority error")
	}
	if err := reg.Register(Registration{ID: "cat-dup-prio", Scope: ScopeCategory, Category: commands.CategoryGeneral, Priority: 5, Handler: makeMW("dup")}); err == nil {
		t.Fatalf("expected duplicate category priority error")
	}

	if !reg.Has("global-high") || !reg.HasCommandMiddleware("cmd-a") || reg.HasCommandMiddleware("global-high") {
		t.Fatalf("Has / HasCommandMiddleware mismatch")
	}

	listed := reg.List()
	if len(listed) != 7 || listed[0].ID != "global-high" {
		t.Fatalf("unexpected List(): %+v", listed)
	}
	if listed[0].Handler.Name() != "global-high" {
		t.Fatalf("Handler.Name() = %q", listed[0].Handler.Name())
	}

	// Unknown command middleware fails BuildPipeline.
	badCmd := commands.Command{
		Name:     "bad",
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "bad", Description: "d"},
		Config:   commands.Config{Middleware: []string{"does-not-exist"}},
	}
	if _, err := reg.BuildPipeline(badCmd); err == nil {
		t.Fatalf("expected unknown command middleware error")
	}

	// Build and execute full pipeline (deduplicates repeated command middleware IDs).
	cmd := commands.Command{
		Name:     "ping",
		Category: commands.CategoryGeneral,
		Data:     discord.SlashCommandCreate{Name: "ping", Description: "d"},
		Config:   commands.Config{Middleware: []string{"cmd-b", "cmd-a", "cmd-a", "cmd-high"}},
	}
	pipeline, err := reg.BuildPipeline(cmd)
	if err != nil {
		t.Fatalf("BuildPipeline() error: %v", err)
	}

	if err := Execute(&commands.Context{Context: context.Background()}, pipeline); err != nil {
		t.Fatalf("Execute() error: %v", err)
	}
	want := []string{"global-high", "global-low", "cat-high", "cat-low", "cmd-high", "cmd-a", "cmd-b"}
	if !slices.Equal(order, want) {
		t.Fatalf("execution order = %v, want %v", order, want)
	}

	// Freeze blocks further registrations.
	reg.Freeze()
	if err := reg.Register(Registration{ID: "after-freeze", Scope: ScopeCommand, Handler: makeMW("x")}); err == nil {
		t.Fatalf("expected error after Freeze")
	}
}

func TestMiddlewareShortCircuitAndCancellation(t *testing.T) {
	t.Parallel()

	calledSecond := false
	pipeline := []Registration{
		{
			ID:    "reject",
			Scope: ScopeGlobal,
			Handler: Func{
				MiddlewareName: "reject",
				Fn: func(*commands.Context) error {
					return apperr.NewUser(apperr.CategoryPermission, "denied")
				},
			},
		},
		{
			ID:    "second",
			Scope: ScopeGlobal,
			Handler: Func{
				MiddlewareName: "second",
				Fn: func(*commands.Context) error {
					calledSecond = true
					return nil
				},
			},
		},
	}

	err := Execute(&commands.Context{Context: context.Background()}, pipeline)
	if !apperr.IsCategory(err, apperr.CategoryPermission) {
		t.Fatalf("expected permission error, got %v", err)
	}
	if calledSecond {
		t.Fatalf("second middleware should not have executed after rejection")
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	err = Execute(&commands.Context{Context: ctx}, pipeline)
	if !apperr.IsCategory(err, apperr.CategoryCanceled) {
		t.Fatalf("expected canceled error, got %v", err)
	}
}
