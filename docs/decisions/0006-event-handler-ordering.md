# ADR-0006: Event Handler Ordering

## Context
Multiple handlers may subscribe to the same Discord event (e.g., logging, anti-spam, leveling on `message_create`) and require deterministic sequential execution order.

## Decision
Organize event handlers into numbered files under `internal/events/<event_name>/<NNN>.go`, parse numeric priority strictly as integers (not alphabetically), reject duplicate priorities, and execute handlers sequentially in **descending numeric order** (e.g. `010.go` -> `002.go` -> `001.go`).

## Alternatives Considered
- Ascending order: Less intuitive when higher priority numbers are expected to run earlier (consistent with middleware priority).
- Alphabetical filename sorting: Fails when comparing `010.go` vs `2.go` or `100.go` vs `20.go`.

## Benefits
- Deterministic, human-readable execution order directly visible in directory listings.
- Consistent descending-priority mental model shared with middleware.

## Trade-offs & Consequences
- All non-test Go files inside `internal/events/<event_name>/` must follow the numeric filename convention.
