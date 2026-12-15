# ADR-0007: Scoped Middleware Pipeline

## Context
Commands require reusable pre-execution validation (availability, guild-only enforcement, category permissions, command-specific guards) without duplicating boilerplate in every command handler.

## Decision
Implement a pre-execution validation pipeline (`internal/framework/middleware`) with three ordered scopes: **Global -> Category -> Command**, sorted in descending numeric priority within each scope, short-circuiting on the first error or context cancellation.

## Alternatives Considered
- Around-handler HTTP-style middleware chains: Adds nesting complexity for pre-execution validation; observability/timing is handled separately via `interactions.ExecutionHook`.

## Benefits
- Predictable execution order where mandatory global security checks always run first.
- Clean separation between user-facing rejections (`apperr.CategoryPermission` / `CategoryUser`) and unexpected internal errors.

## Trade-offs & Consequences
- Post-execution metrics or cleanup use `ExecutionHook` rather than wrapping the command executor.
