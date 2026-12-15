package modules

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/apperr"
)

type stubModule struct {
	id          string
	deps        []string
	intents     gateway.Intents
	initErr     error
	shutdownErr error
	log         *[]string
}

func (s *stubModule) ID() string               { return s.id }
func (s *stubModule) Metadata() Metadata       { return Metadata{Name: s.id, Version: "0.1.0"} }
func (s *stubModule) Dependencies() []string   { return s.deps }
func (s *stubModule) Intents() gateway.Intents { return s.intents }

func (s *stubModule) Init(context.Context) error {
	if s.log != nil {
		*s.log = append(*s.log, "init:"+s.id)
	}
	return s.initErr
}

func (s *stubModule) Shutdown(context.Context) error {
	if s.log != nil {
		*s.log = append(*s.log, "shutdown:"+s.id)
	}
	return s.shutdownErr
}

func TestManagerLifecycleAndDependencies(t *testing.T) {
	t.Parallel()

	mgr := NewManager()

	// Validation errors.
	if err := mgr.Register(nil); err == nil {
		t.Fatalf("expected nil module error")
	}
	if err := mgr.Register(&stubModule{id: "INVALID!"}); err == nil {
		t.Fatalf("expected invalid ID error")
	}

	var trace []string
	modA := &stubModule{id: "alpha", deps: []string{"core"}, intents: gateway.IntentGuilds, log: &trace}
	modCore := &stubModule{id: "core", intents: gateway.IntentGuildMessages, log: &trace}
	modZ := &stubModule{id: "zebra", deps: []string{"alpha"}, log: &trace}

	for _, mod := range []Module{modZ, modA, modCore} {
		if err := mgr.Register(mod); err != nil {
			t.Fatalf("Register(%s) error: %v", mod.ID(), err)
		}
	}
	if err := mgr.Register(&stubModule{id: "core"}); err == nil {
		t.Fatalf("expected duplicate module error")
	}

	if mgr.RequiredIntents() != (gateway.IntentGuilds | gateway.IntentGuildMessages) {
		t.Fatalf("unexpected RequiredIntents: %v", mgr.RequiredIntents())
	}
	if listed := mgr.List(); len(listed) != 3 || listed[0].ID() != "alpha" || listed[1].ID() != "core" || listed[2].ID() != "zebra" {
		t.Fatalf("unexpected List(): %+v", listed)
	}

	if err := mgr.InitAll(context.Background()); err != nil {
		t.Fatalf("InitAll() error: %v", err)
	}
	if err := mgr.ShutdownAll(context.Background()); err != nil {
		t.Fatalf("ShutdownAll() error: %v", err)
	}

	want := []string{"init:core", "init:alpha", "init:zebra", "shutdown:zebra", "shutdown:alpha", "shutdown:core"}
	if !slices.Equal(trace, want) {
		t.Fatalf("trace = %v, want %v", trace, want)
	}
}

func TestManagerErrorsMissingDepCycleAndRollback(t *testing.T) {
	t.Parallel()

	// Missing dependency.
	m1 := NewManager()
	_ = m1.Register(&stubModule{id: "a", deps: []string{"missing"}})
	if err := m1.InitAll(context.Background()); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected missing dep error, got %v", err)
	}

	// Circular dependency.
	m2 := NewManager()
	_ = m2.Register(&stubModule{id: "a", deps: []string{"b"}})
	_ = m2.Register(&stubModule{id: "b", deps: []string{"a"}})
	if _, err := m2.ResolveOrder(); !apperr.IsCategory(err, apperr.CategoryRegistration) {
		t.Fatalf("expected cycle error, got %v", err)
	}

	// Partial init failure rolls back already-initialized modules cleanly.
	var trace []string
	m3 := NewManager()
	_ = m3.Register(&stubModule{id: "first", log: &trace})
	_ = m3.Register(&stubModule{id: "second", deps: []string{"first"}, initErr: errors.New("init boom"), log: &trace})
	if err := m3.InitAll(context.Background()); err == nil {
		t.Fatalf("expected init error")
	}
	if !slices.Equal(trace, []string{"init:first", "init:second", "shutdown:first"}) {
		t.Fatalf("unexpected rollback trace: %v", trace)
	}

	// Rollback failure is joined with init error.
	m4 := NewManager()
	_ = m4.Register(&stubModule{id: "first", shutdownErr: errors.New("shutdown boom")})
	_ = m4.Register(&stubModule{id: "second", deps: []string{"first"}, initErr: errors.New("init boom")})
	if err := m4.InitAll(context.Background()); err == nil {
		t.Fatalf("expected combined init+rollback error")
	}
}
