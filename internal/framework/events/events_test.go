package events

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	disgoevents "github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"

	"github.com/maybeizen/astra/internal/apperr"
)

func TestDispatcherRegistrationAndDescendingOrder(t *testing.T) {
	t.Parallel()

	d := NewDispatcher(nil, 0, 0)

	// Invalid registrations.
	if err := Register(d, Handler[string]{Event: "e", Order: 1, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected missing name error")
	}
	if err := Register(d, Handler[string]{Name: "a", Order: 1, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected missing event error")
	}
	if err := Register(d, Handler[string]{Name: "a", Event: "e", Order: 0, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected non-positive order error")
	}
	if err := Register(d, Handler[string]{Name: "a", Event: "e", Order: 1}); err == nil {
		t.Fatalf("expected nil execute error")
	}
	if err := Register(d, Handler[string]{Name: "a", Event: "e", Order: 1, Config: Config{Timeout: -1}, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected negative timeout error")
	}

	var order []int
	registerOrder := func(name string, ord int, enabled bool, intent gateway.Intents) {
		t.Helper()
		if err := Register(d, Handler[string]{
			Name:   name,
			Event:  "demo",
			Order:  ord,
			Config: Config{Enabled: enabled, Intents: intent},
			Execute: func(ctx *Context[string]) error {
				order = append(order, ctx.Order)
				return nil
			},
		}); err != nil {
			t.Fatalf("Register(%s) error: %v", name, err)
		}
	}

	// Register in non-sorted order including 010 vs 002 to prove numeric (not lexicographic) sorting.
	registerOrder("h2", 2, true, gateway.IntentGuilds)
	registerOrder("h10", 10, true, gateway.IntentGuildMessages)
	registerOrder("h1", 1, true, gateway.IntentsNone)
	registerOrder("h5_disabled", 5, false, gateway.IntentDirectMessages)

	// Duplicate order and duplicate name fail.
	if err := Register(d, Handler[string]{Name: "dup_order", Event: "demo", Order: 2, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected duplicate order error")
	}
	if err := Register(d, Handler[string]{Name: "h2", Event: "demo", Order: 99, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected duplicate name error")
	}

	if d.RequiredIntents() != (gateway.IntentGuilds | gateway.IntentGuildMessages) {
		t.Fatalf("unexpected intents: %v", d.RequiredIntents())
	}

	listed := d.List()
	if len(listed) != 4 || listed[0].Order != 10 || listed[1].Order != 5 || listed[2].Order != 2 || listed[3].Order != 1 {
		t.Fatalf("unexpected List() order: %+v", listed)
	}

	d.Freeze()
	if err := Register(d, Handler[string]{Name: "late", Event: "demo", Order: 20, Execute: func(*Context[string]) error { return nil }}); err == nil {
		t.Fatalf("expected frozen error")
	}

	if err := Dispatch(context.Background(), d, "demo", "payload"); err != nil {
		t.Fatalf("Dispatch() error: %v", err)
	}
	if !slices.Equal(order, []int{10, 2, 1}) {
		t.Fatalf("execution order = %v, want [10 2 1]", order)
	}

	// Wrong event type returns internal mismatch error.
	if err := Dispatch(context.Background(), d, "demo", 12345); !apperr.IsCategory(err, apperr.CategoryInternal) {
		t.Fatalf("expected type mismatch internal error, got %v", err)
	}

	// Context cancellation stops dispatch immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := Dispatch(ctx, d, "demo", "payload"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestDispatcherErrorPoliciesPanicAndAsync(t *testing.T) {
	t.Parallel()

	d := NewDispatcher(nil, 2*time.Second, 1)

	// Continue policy logs and continues to next handler; panic is recovered cleanly.
	var secondRan bool
	_ = Register(d, Handler[string]{
		Name:   "panic_continue",
		Event:  "err_continue",
		Order:  2,
		Config: Config{Enabled: true, ErrorPolicy: ErrorPolicyContinue, Timeout: time.Second},
		Execute: func(*Context[string]) error {
			panic("boom")
		},
	})
	_ = Register(d, Handler[string]{
		Name:   "after_panic",
		Event:  "err_continue",
		Order:  1,
		Config: Config{Enabled: true},
		Execute: func(*Context[string]) error {
			secondRan = true
			return nil
		},
	})
	if err := Dispatch(context.Background(), d, "err_continue", "x"); err != nil || !secondRan {
		t.Fatalf("continue policy failed: err=%v secondRan=%v", err, secondRan)
	}

	// Retry policy succeeds on 2nd attempt.
	var attempts atomic.Int32
	_ = Register(d, Handler[string]{
		Name:   "retry_ok",
		Event:  "retry_event",
		Order:  1,
		Config: Config{Enabled: true, ErrorPolicy: ErrorPolicyRetry, MaxRetries: 2, RetryDelay: time.Millisecond},
		Execute: func(*Context[string]) error {
			if attempts.Add(1) == 1 {
				return errors.New("transient")
			}
			return nil
		},
	})
	if err := Dispatch(context.Background(), d, "retry_event", "x"); err != nil || attempts.Load() != 2 {
		t.Fatalf("retry policy failed: err=%v attempts=%d", err, attempts.Load())
	}

	// Retry cancellation during RetryDelay.
	_ = Register(d, Handler[string]{
		Name:   "retry_cancel",
		Event:  "retry_cancel",
		Order:  1,
		Config: Config{Enabled: true, ErrorPolicy: ErrorPolicyRetry, MaxRetries: 2, RetryDelay: time.Hour},
		Execute: func(*Context[string]) error {
			return errors.New("always fails")
		},
	})
	ctxCancel, cancel := context.WithTimeout(context.Background(), 15*time.Millisecond)
	defer cancel()
	if err := Dispatch(ctxCancel, d, "retry_cancel", "x"); err == nil {
		t.Fatalf("expected context deadline during retry delay")
	}

	// Retry with zero delay still checks ctx.Err().
	if err := sleepContext(context.Background(), 0); err != nil {
		t.Fatalf("sleepContext(0) error: %v", err)
	}

	// Bounded async dispatch & Wait timeout.
	block := make(chan struct{})
	started := make(chan struct{})
	_ = Register(d, Handler[string]{
		Name:   "blocker",
		Event:  "async_block",
		Order:  1,
		Config: Config{Enabled: true},
		Execute: func(*Context[string]) error {
			close(started)
			<-block
			return nil
		},
	})
	if err := DispatchAsync(context.Background(), d, "async_block", "a"); err != nil {
		t.Fatalf("DispatchAsync() error: %v", err)
	}
	<-started

	// Pool size is 1, so second DispatchAsync with canceled ctx fails immediately.
	canceledCtx, cancel2 := context.WithCancel(context.Background())
	cancel2()
	if err := DispatchAsync(canceledCtx, d, "async_block", "b"); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled when pool full, got %v", err)
	}

	// Wait with expired ctx returns deadline exceeded.
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancelWait()
	if err := d.Wait(waitCtx); err == nil {
		t.Fatalf("expected Wait timeout while blocked")
	}

	close(block)
	if err := d.Wait(context.Background()); err != nil {
		t.Fatalf("Wait() error after unblock: %v", err)
	}

	// DisgoListeners wiring invokes DispatchAsync for ready, message_create, guild_member_join.
	listeners := d.DisgoListeners(context.Background())
	if len(listeners) != 3 {
		t.Fatalf("expected 3 Disgo listeners, got %d", len(listeners))
	}
	listeners[0].OnEvent(&disgoevents.Ready{})
	listeners[1].OnEvent(&disgoevents.MessageCreate{})
	listeners[2].OnEvent(&disgoevents.GuildMemberJoin{})
	if err := d.Wait(context.Background()); err != nil {
		t.Fatalf("Wait() after DisgoListeners error: %v", err)
	}
	// Wait when already idle returns immediately.
	if err := d.Wait(context.Background()); err != nil {
		t.Fatalf("Wait() when idle error: %v", err)
	}
}
