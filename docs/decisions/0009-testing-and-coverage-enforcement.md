# ADR-0009: Strict Testing & 100% Statement Coverage Enforcement

## Context
Core framework regressions affect every future feature module. Rounded coverage percentages or excluded packages can hide untested error paths.

## Decision
Enforce **100% unit-test statement coverage** across all first-party executable Go packages using exact covered vs. total statement counts (`internal/cli/coverage`, invoked via `astra-cli test --coverage`), alongside `-race`, `go vet`, `golangci-lint`, and `govulncheck`.

## Alternatives Considered
- Soft coverage threshold (e.g., 80%): Allows critical error-handling and cleanup paths to silently decay.

## Benefits
- Forces clean dependency injection and testable interfaces throughout the entire codebase.
- Detects any newly added package omitted from coverage collection.

## Trade-offs & Consequences
- Requires injecting thin abstractions for OS/Discord boundaries so tests never need live network calls or credentials.
