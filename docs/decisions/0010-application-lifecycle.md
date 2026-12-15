# ADR-0010: Application Lifecycle Management

## Context
A Discord bot must start subsystems in deterministic order (config -> registries -> modules -> Discord client -> gateway) and shut down cleanly on `SIGINT`/`SIGTERM` without leaving orphaned goroutines.

## Decision
Centralize startup and graceful shutdown inside `internal/app` using `signal.NotifyContext`, topological module initialization with rollback on partial failure, bounded event-dispatcher draining, and a configurable `ASTRA_SHUTDOWN_TIMEOUT`.

## Alternatives Considered
- Managing startup/shutdown directly in `cmd/astra/main.go`: Difficult to unit-test and prone to resource leaks.

## Benefits
- Complete lifecycle is unit-testable with fake Discord clients and deterministic contexts.
- Partial startup failures cleanly roll back already-initialized modules.

## Trade-offs & Consequences
- All background work must register with a lifecycle-managed coordinator (`Dispatcher`, `Module`) rather than spawning unmanaged goroutines.
