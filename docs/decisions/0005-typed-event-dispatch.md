# ADR-0005: Typed Event Dispatch

## Context
Discord gateway events have distinct Go struct types (`*events.Ready`, `*events.MessageCreate`, `*events.GuildMemberJoin`). Handlers should not perform manual `any` type assertions.

## Decision
Implement a generic `events.Handler[E any]` and `events.Context[E any]` API (`internal/framework/events`), isolating internal type erasure strictly within `Dispatcher`.

## Alternatives Considered
- Untyped `func(event any) error` handlers: Loses compile-time safety.
- Registering every handler independently on Disgo: Cannot guarantee deterministic sequential ordering across handlers.

## Benefits
- Compile-time type safety for every event handler.
- Single Disgo listener entry point per supported event type with bounded concurrent dispatch across event occurrences.

## Trade-offs & Consequences
- Adding a new Disgo event type requires adding one typed listener mapping in `Dispatcher.DisgoListeners` and `templates.supportedDisgoEventType`.
