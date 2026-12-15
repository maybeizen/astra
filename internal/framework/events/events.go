// Package events implements Astra's compile-time typed event registration and deterministic
// sequential dispatch system on top of Disgo event listeners.
package events

import (
	"context"
	"fmt"
	"log/slog"
	"reflect"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/bot"
	disgoevents "github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/apperr"
	"github.com/maybeizen/astra/internal/logging"
)

// Supported Disgo event names used for directory discovery and dispatch routing.
const (
	EventReady             = "ready"
	EventMessageCreate     = "message_create"
	EventGuildMemberJoin   = "guild_member_join"
	EventInteractionCreate = "interaction_create"
)

// ErrorPolicy defines how the event pipeline reacts when a handler returns an error.
type ErrorPolicy uint8

const (
	// ErrorPolicyStop halts execution of remaining handlers for the event occurrence.
	ErrorPolicyStop ErrorPolicy = iota
	// ErrorPolicyContinue logs the error and proceeds to the next handler.
	ErrorPolicyContinue
	// ErrorPolicyRetry retries an explicitly retryable handler up to MaxRetries times.
	ErrorPolicyRetry
)

// Config holds execution policies for an event handler.
type Config struct {
	Enabled     bool
	Timeout     time.Duration
	ErrorPolicy ErrorPolicy
	MaxRetries  int
	RetryDelay  time.Duration
	Intents     gateway.Intents
}

// Context is the strongly typed execution context passed to an event handler.
type Context[E any] struct {
	Context context.Context
	Event   E
	Name    string
	EventID string
	Order   int
	Logger  *slog.Logger
}

// Executor handles a typed event occurrence.
type Executor[E any] func(ctx *Context[E]) error

// Handler defines an independently registerable, strongly typed event handler.
type Handler[E any] struct {
	Name    string
	Event   string
	Order   int
	Config  Config
	Execute Executor[E]
}

// Descriptor exposes non-generic metadata for registry listing and inspection.
type Descriptor struct {
	Name        string
	Event       string
	Order       int
	Enabled     bool
	ErrorPolicy ErrorPolicy
	Intents     gateway.Intents
}

type registeredHandler struct {
	descriptor Descriptor
	config     Config
	eventType  reflect.Type
	invoke     func(ctx context.Context, logger *slog.Logger, rawEvent any) error
}

// Dispatcher owns registered event handlers and enforces deterministic descending-order
// sequential execution per event occurrence with bounded concurrency across occurrences.
type Dispatcher struct {
	mu             sync.RWMutex
	frozen         bool
	pipelines      map[string][]registeredHandler
	logger         *slog.Logger
	defaultTimeout time.Duration

	sem      chan struct{}
	inflight sync.Mutex
	active   int
	idleCh   chan struct{}
}

// NewDispatcher creates a Dispatcher with bounded concurrent event dispatch workers.
func NewDispatcher(logger *slog.Logger, defaultTimeout time.Duration, maxConcurrent int) *Dispatcher {
	if logger == nil {
		logger = slog.Default()
	}
	if defaultTimeout <= 0 {
		defaultTimeout = 30 * time.Second
	}
	if maxConcurrent <= 0 {
		maxConcurrent = 32
	}
	return &Dispatcher{
		pipelines:      make(map[string][]registeredHandler),
		logger:         logging.WithComponent(logger, "event_dispatcher"),
		defaultTimeout: defaultTimeout,
		sem:            make(chan struct{}, maxConcurrent),
	}
}

// Register validates and registers a strongly typed Handler[E] on the Dispatcher.
// Duplicate numeric Order values within the same event pipeline are rejected.
func Register[E any](d *Dispatcher, h Handler[E]) error {
	if strings.TrimSpace(h.Name) == "" {
		return apperr.New(apperr.CategoryRegistration, "event handler Name is required")
	}
	if strings.TrimSpace(h.Event) == "" {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler %q Event name is required", h.Name))
	}
	if h.Order <= 0 {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler %q Order must be positive", h.Name))
	}
	if h.Execute == nil {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler %q Execute function is required", h.Name))
	}
	if h.Config.Timeout < 0 || h.Config.MaxRetries < 0 || h.Config.RetryDelay < 0 {
		return apperr.New(apperr.CategoryRegistration, fmt.Sprintf("event handler %q has negative timeout or retry settings", h.Name))
	}

	d.mu.Lock()
	defer d.mu.Unlock()

	if d.frozen {
		return apperr.New(apperr.CategoryRegistration, "event dispatcher is frozen")
	}

	existing := d.pipelines[h.Event]
	for _, entry := range existing {
		if entry.descriptor.Order == h.Order {
			return apperr.New(
				apperr.CategoryRegistration,
				fmt.Sprintf("duplicate order %d for event %q (%q and %q)", h.Order, h.Event, entry.descriptor.Name, h.Name),
			)
		}
		if entry.descriptor.Name == h.Name {
			return apperr.New(
				apperr.CategoryRegistration,
				fmt.Sprintf("duplicate handler name %q for event %q", h.Name, h.Event),
			)
		}
	}

	eventType := reflect.TypeFor[E]()
	entry := registeredHandler{
		descriptor: Descriptor{
			Name:        h.Name,
			Event:       h.Event,
			Order:       h.Order,
			Enabled:     h.Config.Enabled,
			ErrorPolicy: h.Config.ErrorPolicy,
			Intents:     h.Config.Intents,
		},
		config:    h.Config,
		eventType: eventType,
		invoke: func(ctx context.Context, logger *slog.Logger, rawEvent any) error {
			typed, ok := rawEvent.(E)
			if !ok {
				return apperr.New(apperr.CategoryInternal, fmt.Sprintf("event type mismatch for handler %q", h.Name))
			}
			return h.Execute(&Context[E]{
				Context: ctx,
				Event:   typed,
				Name:    h.Name,
				EventID: h.Event,
				Order:   h.Order,
				Logger:  logger,
			})
		},
	}

	existing = append(existing, entry)
	sort.Slice(existing, func(i, j int) bool {
		return existing[i].descriptor.Order > existing[j].descriptor.Order
	})
	d.pipelines[h.Event] = existing
	return nil
}

// Freeze locks the Dispatcher against further handler registrations.
func (d *Dispatcher) Freeze() {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.frozen = true
}

// List returns descriptors for all registered handlers sorted by event name then descending order.
func (d *Dispatcher) List() []Descriptor {
	d.mu.RLock()
	defer d.mu.RUnlock()

	eventNames := make([]string, 0, len(d.pipelines))
	for name := range d.pipelines {
		eventNames = append(eventNames, name)
	}
	sort.Strings(eventNames)

	var out []Descriptor
	for _, name := range eventNames {
		for _, h := range d.pipelines[name] {
			out = append(out, h.descriptor)
		}
	}
	return out
}

// RequiredIntents returns the bitwise OR of gateway intents required by all enabled handlers.
func (d *Dispatcher) RequiredIntents() gateway.Intents {
	d.mu.RLock()
	defer d.mu.RUnlock()

	var intents gateway.Intents
	for _, handlers := range d.pipelines {
		for _, h := range handlers {
			if h.descriptor.Enabled {
				intents |= h.descriptor.Intents
			}
		}
	}
	return intents
}

// Dispatch executes all enabled handlers for eventName sequentially in descending numeric order.
func Dispatch[E any](ctx context.Context, d *Dispatcher, eventName string, event E) error {
	d.mu.RLock()
	pipeline := append([]registeredHandler(nil), d.pipelines[eventName]...)
	d.mu.RUnlock()

	for _, h := range pipeline {
		if !h.descriptor.Enabled {
			continue
		}
		if err := ctx.Err(); err != nil {
			return err
		}

		err := d.runHandler(ctx, h, event)
		if err == nil {
			continue
		}

		if h.config.ErrorPolicy == ErrorPolicyContinue {
			continue
		}
		return err
	}
	return nil
}

// DispatchAsync schedules a typed event dispatch onto the bounded worker pool.
// If ctx is canceled before a worker slot becomes available, DispatchAsync returns ctx.Err().
func DispatchAsync[E any](ctx context.Context, d *Dispatcher, eventName string, event E) error {
	select {
	case d.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}

	d.inflight.Lock()
	if d.active == 0 {
		d.idleCh = make(chan struct{})
	}
	d.active++
	d.inflight.Unlock()

	go func() {
		defer func() {
			<-d.sem
			d.inflight.Lock()
			d.active--
			if d.active == 0 {
				close(d.idleCh)
			}
			d.inflight.Unlock()
		}()
		_ = Dispatch(ctx, d, eventName, event)
	}()
	return nil
}

// Wait blocks until all in-flight asynchronous dispatches finish or ctx expires.
func (d *Dispatcher) Wait(ctx context.Context) error {
	d.inflight.Lock()
	if d.active == 0 {
		d.inflight.Unlock()
		return nil
	}
	ch := d.idleCh
	d.inflight.Unlock()

	select {
	case <-ch:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// DisgoListeners returns one Disgo typed EventListener per supported event type,
// routing gateway events into Astra's bounded Dispatcher.
func (d *Dispatcher) DisgoListeners(ctx context.Context) []bot.EventListener {
	return []bot.EventListener{
		bot.NewListenerFunc(func(e *disgoevents.Ready) {
			_ = DispatchAsync(ctx, d, EventReady, e)
		}),
		bot.NewListenerFunc(func(e *disgoevents.MessageCreate) {
			_ = DispatchAsync(ctx, d, EventMessageCreate, e)
		}),
		bot.NewListenerFunc(func(e *disgoevents.GuildMemberJoin) {
			_ = DispatchAsync(ctx, d, EventGuildMemberJoin, e)
		}),
	}
}

func (d *Dispatcher) runHandler(parentCtx context.Context, h registeredHandler, rawEvent any) error {
	logger := logging.WithEvent(d.logger, h.descriptor.Event, h.descriptor.Name)
	maxAttempts := 1
	if h.config.ErrorPolicy == ErrorPolicyRetry && h.config.MaxRetries > 0 {
		maxAttempts += h.config.MaxRetries
	}

	var lastErr error
	for attempt := 1; attempt <= maxAttempts; attempt++ {
		start := time.Now()
		lastErr = d.invokeOnce(parentCtx, logger, h, rawEvent)
		if lastErr == nil {
			return nil
		}

		logger.ErrorContext(parentCtx, "event handler failed", append(logging.ErrorAttrs(lastErr, time.Since(start)), slog.Int("attempt", attempt))...)
		if attempt < maxAttempts {
			if err := sleepContext(parentCtx, h.config.RetryDelay); err != nil {
				return err
			}
		}
	}
	return lastErr
}

func (d *Dispatcher) invokeOnce(parentCtx context.Context, logger *slog.Logger, h registeredHandler, rawEvent any) (retErr error) {
	timeout := h.config.Timeout
	if timeout <= 0 {
		timeout = d.defaultTimeout
	}
	execCtx, cancel := context.WithTimeout(parentCtx, timeout)
	defer cancel()

	defer func() {
		if rec := recover(); rec != nil {
			retErr = apperr.New(apperr.CategoryInternal, fmt.Sprintf("event handler %q panicked: %v", h.descriptor.Name, rec))
		}
	}()

	return h.invoke(execCtx, logger, rawEvent)
}

func sleepContext(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return ctx.Err()
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
