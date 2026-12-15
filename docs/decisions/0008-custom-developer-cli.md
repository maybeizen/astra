# ADR-0008: Custom Developer CLI (`astra-cli`)

## Context
Astra requires cross-platform build, test, strict coverage enforcement, code scaffolding, and AST-based registry generation without depending on Node.js, shell scripts, or a running Discord bot.

## Decision
Implement a standalone Go CLI (`cmd/astra-cli`, `internal/cli/`) using only Go's standard library and `golang.org/x/sync/errgroup`, with optional `package.json` script aliases.

## Alternatives Considered
- `Makefile` + shell scripts: Poor Windows compatibility and fragile argument handling.
- Third-party CLI frameworks (Cobra/Viper): Unnecessary dependency weight for an internal project CLI.

## Benefits
- Zero external runtime dependencies; works identically on Linux, macOS, and Windows.
- Safe subprocess execution via `exec.CommandContext` without shell interpolation.

## Trade-offs & Consequences
- Subcommand routing and flag parsing are maintained internally in `internal/cli/commands`.
