# ADR-0004: Compile-Time Registry Generation

## Context
Developers should be able to add a new command, event handler, middleware, or module file without manually editing central bootstrap files, while preserving Go's compile-time safety.

## Decision
Use deterministic AST-based Go code generation (`astra-cli generate` -> `internal/registry/registry_gen.go`) via `go/parser`, `go/ast`, `go/token`, and `go/format`.

## Alternatives Considered
- **`init()` side-effect registration**: Hidden initialization order, global mutable state, and poor test isolation.
- **Go `plugin` package / runtime loading**: Platform-limited, brittle, and incompatible with static single-binary builds.

## Benefits
- Zero runtime reflection or dynamic loading.
- Deterministic, reviewable generated code committed to Git and verified in CI (`astra-cli generate --check`).
- `astra-cli` does not import `internal/registry`, so the generator compiles even if the manifest is stale.

## Trade-offs & Consequences
- Developers must run `astra-cli generate` (automatically invoked by `astra-cli new`) when adding or removing components.
