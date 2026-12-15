// Package modules provides Astra's modular monolith feature module registration,
// dependency resolution, circular dependency detection, and deterministic lifecycle management.
package modules

import (
	"context"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"sync"

	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/apperr"
)

var validModuleIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,31}$`)

// Metadata describes a registered Astra feature module.
type Metadata struct {
	Name        string
	Description string
	Version     string
}

// Module defines the contract for an independent Astra feature domain.
// Application-wide registration is distinct from future per-guild module enablement.
type Module interface {
	ID() string
	Metadata() Metadata
	Dependencies() []string
	Intents() gateway.Intents
	Init(ctx context.Context) error
	Shutdown(ctx context.Context) error
}

// GuildEnablementChecker is an extension point for future per-guild module configuration.
type GuildEnablementChecker interface {
	IsModuleEnabled(ctx context.Context, guildID uint64, moduleID string) (bool, error)
}

// Manager coordinates module registration, topological ordering, initialization, and shutdown.
type Manager struct {
	mu          sync.RWMutex
	modules     map[string]Module
	initialized []Module
}

// NewManager creates an empty Module Manager.
func NewManager() *Manager {
	return &Manager{
		modules: make(map[string]Module),
	}
}

// Register validates and adds a Module to the Manager.
func (m *Manager) Register(mod Module) error {
	if mod == nil {
		return apperr.New(apperr.CategoryRegistration, "module must not be nil")
	}
	id := mod.ID()
	if !validModuleIDPattern.MatchString(id) {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("invalid module ID %q", id))
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.modules[id]; exists {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("duplicate module ID %q", id))
	}
	m.modules[id] = mod
	return nil
}

// List returns all registered modules sorted deterministically by ID.
func (m *Manager) List() []Module {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids := make([]string, 0, len(m.modules))
	for id := range m.modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	out := make([]Module, 0, len(ids))
	for _, id := range ids {
		out = append(out, m.modules[id])
	}
	return out
}

// RequiredIntents returns the combined gateway intents declared by all registered modules.
func (m *Manager) RequiredIntents() gateway.Intents {
	var intents gateway.Intents
	for _, mod := range m.List() {
		intents |= mod.Intents()
	}
	return intents
}

// ResolveOrder returns modules in deterministic topological initialization order.
// Returns an error if any dependency is missing or a cycle exists.
func (m *Manager) ResolveOrder() ([]Module, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	ids := make([]string, 0, len(m.modules))
	for id := range m.modules {
		ids = append(ids, id)
	}
	sort.Strings(ids)

	const (
		unvisited = 0
		visiting  = 1
		visited   = 2
	)
	state := make(map[string]int, len(ids))
	order := make([]Module, 0, len(ids))

	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case visiting:
			return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("circular module dependency detected involving %q", id))
		case visited:
			return nil
		}
		state[id] = visiting

		mod := m.modules[id]
		deps := append([]string(nil), mod.Dependencies()...)
		sort.Strings(deps)
		for _, depID := range deps {
			if _, ok := m.modules[depID]; !ok {
				return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("module %q depends on unknown module %q", id, depID))
			}
			if err := visit(depID); err != nil {
				return err
			}
		}

		state[id] = visited
		order = append(order, mod)
		return nil
	}

	for _, id := range ids {
		if err := visit(id); err != nil {
			return nil, err
		}
	}
	return order, nil
}

// InitAll initializes all modules in topological dependency order.
// If any module fails to initialize, already-initialized modules are shut down in reverse order.
func (m *Manager) InitAll(ctx context.Context) error {
	ordered, err := m.ResolveOrder()
	if err != nil {
		return err
	}

	initialized := make([]Module, 0, len(ordered))
	for _, mod := range ordered {
		if err := mod.Init(ctx); err != nil {
			rollbackErr := shutdownReverse(ctx, initialized)
			if rollbackErr != nil {
				return apperr.Wrap(apperr.CategoryInternal, fmt.Sprintf("init module %q (rollback also failed)", mod.ID()), errors.Join(err, rollbackErr))
			}
			return apperr.Wrap(apperr.CategoryInternal, fmt.Sprintf("init module %q", mod.ID()), err)
		}
		initialized = append(initialized, mod)
	}

	m.mu.Lock()
	m.initialized = initialized
	m.mu.Unlock()
	return nil
}

// ShutdownAll shuts down all initialized modules in reverse initialization order.
func (m *Manager) ShutdownAll(ctx context.Context) error {
	m.mu.Lock()
	toShutdown := m.initialized
	m.initialized = nil
	m.mu.Unlock()

	return shutdownReverse(ctx, toShutdown)
}

func shutdownReverse(ctx context.Context, mods []Module) error {
	var errs []error
	for i := len(mods) - 1; i >= 0; i-- {
		if err := mods[i].Shutdown(ctx); err != nil {
			errs = append(errs, apperr.Wrap(apperr.CategoryInternal, fmt.Sprintf("shutdown module %q", mods[i].ID()), err))
		}
	}
	return errors.Join(errs...)
}
