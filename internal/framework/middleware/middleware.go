// Package middleware provides a scoped, deterministic pre-execution validation pipeline
// for Astra application commands across Global, Category, and Command scopes.
package middleware

import (
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/framework/commands"
)

// Scope defines where a middleware validator applies in the execution pipeline.
type Scope string

const (
	// ScopeGlobal applies to all commands.
	ScopeGlobal Scope = "global"
	// ScopeCategory applies to all commands within a specific Category.
	ScopeCategory Scope = "category"
	// ScopeCommand applies only to commands that reference the middleware ID.
	ScopeCommand Scope = "command"
)

// Middleware validates a command execution context before the command runs.
// Returning nil allows execution to proceed; returning an error rejects execution and
// short-circuits all remaining middleware and the command executor.
type Middleware interface {
	Name() string
	Validate(ctx *commands.Context) error
}

// Func adapts a function to the Middleware interface with an explicit name.
type Func struct {
	MiddlewareName string
	Fn             func(ctx *commands.Context) error
}

// Name returns the middleware identifier.
func (f Func) Name() string {
	return f.MiddlewareName
}

// Validate invokes the wrapped validation function.
func (f Func) Validate(ctx *commands.Context) error {
	return f.Fn(ctx)
}

// Registration associates a Middleware implementation with its scope, target, and priority.
// Higher Priority values execute earlier (descending numeric order).
type Registration struct {
	ID        string
	Scope     Scope
	Category  commands.Category
	Priority  int
	Mandatory bool
	Handler   Middleware
}

// Validate checks registration invariants.
func (r Registration) Validate() error {
	if strings.TrimSpace(r.ID) == "" {
		return apperr.New(apperr.CategoryRegistration, "middleware ID is required")
	}
	if r.Handler == nil {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("middleware %q handler is required", r.ID))
	}
	switch r.Scope {
	case ScopeGlobal:
		if r.Category != "" {
			return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("global middleware %q must not set Category", r.ID))
		}
	case ScopeCategory:
		if err := commands.ValidateCategory(r.Category); err != nil {
			return apperr.Wrap(apperr.CategoryRegistration, fmt.Sprintf("category middleware %q has invalid category", r.ID), err)
		}
	case ScopeCommand:
		if r.Category != "" {
			return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command middleware %q must not set Category", r.ID))
		}
	default:
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("middleware %q has invalid scope %q", r.ID, r.Scope))
	}
	return nil
}

// Registry owns registered middleware validators and builds deterministic pipelines.
type Registry struct {
	mu      sync.RWMutex
	frozen  bool
	byID    map[string]Registration
	global  []Registration
	byCat   map[commands.Category][]Registration
	command map[string]Registration
}

// NewRegistry creates an empty, unfrozen middleware Registry.
func NewRegistry() *Registry {
	return &Registry{
		byID:    make(map[string]Registration),
		byCat:   make(map[commands.Category][]Registration),
		command: make(map[string]Registration),
	}
}

// Register validates and registers a middleware entry.
func (r *Registry) Register(reg Registration) error {
	if err := reg.Validate(); err != nil {
		return err
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if r.frozen {
		return apperr.New(apperr.CategoryRegistration, "middleware registry is frozen")
	}
	if _, exists := r.byID[reg.ID]; exists {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate middleware ID %q", reg.ID))
	}

	switch reg.Scope {
	case ScopeGlobal:
		for _, existing := range r.global {
			if existing.Priority == reg.Priority {
				return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate global middleware priority %d (%q and %q)", reg.Priority, existing.ID, reg.ID))
			}
		}
		r.global = append(r.global, reg)
		sortDescending(r.global)
	case ScopeCategory:
		for _, existing := range r.byCat[reg.Category] {
			if existing.Priority == reg.Priority {
				return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate category %q middleware priority %d (%q and %q)", reg.Category, reg.Priority, existing.ID, reg.ID))
			}
		}
		r.byCat[reg.Category] = append(r.byCat[reg.Category], reg)
		sortDescending(r.byCat[reg.Category])
	case ScopeCommand:
		r.command[reg.ID] = reg
	}

	r.byID[reg.ID] = reg
	return nil
}

// Freeze locks the registry against further registrations.
func (r *Registry) Freeze() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.frozen = true
}

// Has reports whether a middleware with the given ID is registered.
func (r *Registry) Has(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.byID[id]
	return ok
}

// HasCommandMiddleware reports whether a command-scoped middleware with the given ID exists.
func (r *Registry) HasCommandMiddleware(id string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, ok := r.command[id]
	return ok
}

// List returns all registered middleware sorted deterministically by scope, priority descending, and ID.
func (r *Registry) List() []Registration {
	r.mu.RLock()
	defer r.mu.RUnlock()

	out := make([]Registration, 0, len(r.byID))
	for _, reg := range r.byID {
		out = append(out, reg)
	}
	sort.Slice(out, func(i, j int) bool {
		if scopeRank(out[i].Scope) != scopeRank(out[j].Scope) {
			return scopeRank(out[i].Scope) < scopeRank(out[j].Scope)
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// BuildPipeline constructs the ordered middleware pipeline for a command:
// Global (descending priority) -> Category (descending priority) -> Command (descending priority).
func (r *Registry) BuildPipeline(cmd commands.Command) ([]Registration, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	catList := r.byCat[cmd.Category]
	cmdList := make([]Registration, 0, len(cmd.Config.Middleware))
	seen := make(map[string]struct{}, len(cmd.Config.Middleware))

	for _, id := range cmd.Config.Middleware {
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		reg, ok := r.command[id]
		if !ok {
			return nil, apperr.New(apperr.CategoryRegistration, fmt.Sprintf("command %q references unknown command middleware %q", cmd.Name, id))
		}
		cmdList = append(cmdList, reg)
	}
	sortDescending(cmdList)

	pipeline := make([]Registration, 0, len(r.global)+len(catList)+len(cmdList))
	pipeline = append(pipeline, r.global...)
	pipeline = append(pipeline, catList...)
	pipeline = append(pipeline, cmdList...)
	return pipeline, nil
}

// Execute runs the pipeline sequentially, short-circuiting on context cancellation or the first error.
func Execute(ctx *commands.Context, pipeline []Registration) error {
	for _, reg := range pipeline {
		if err := ctx.Context.Err(); err != nil {
			return err
		}
		if err := reg.Handler.Validate(ctx); err != nil {
			return err
		}
	}
	return nil
}

func sortDescending(regs []Registration) {
	sort.Slice(regs, func(i, j int) bool {
		if regs[i].Priority != regs[j].Priority {
			return regs[i].Priority > regs[j].Priority
		}
		return regs[i].ID < regs[j].ID
	})
}

func scopeRank(s Scope) int {
	switch s {
	case ScopeGlobal:
		return 0
	case ScopeCategory:
		return 1
	default:
		return 2
	}
}
