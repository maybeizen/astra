# ADR-0001: Modular Monolith Architecture

## Context
Astra is designed to grow into a multipurpose Discord bot spanning moderation, AutoMod, logging, tickets, leveling, economy, music, and utilities, while remaining self-hostable as a single Go binary.

## Decision
Adopt a **modular monolith** architecture with explicit package boundaries (`internal/framework/`, `internal/platform/`, `internal/app/`, and independent feature packages under `internal/{commands,events,middleware,modules}/`).

## Alternatives Considered
- **Microservices**: Excessive operational complexity for self-hosting and premature distributed-systems overhead.
- **Flat command/handler folder**: Leads to tight coupling and fragile global state as features grow.

## Benefits
- Single-binary deployment and straightforward self-hosting.
- Compile-time type checking across internal contracts.
- Clear domain boundaries without network serialization overhead.

## Trade-offs & Consequences
- Requires disciplined package boundary enforcement and explicit dependency injection to prevent import cycles.
