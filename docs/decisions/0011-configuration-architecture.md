# ADR-0011: Configuration Architecture

## Context
Astra needs typed, fail-fast application configuration (tokens, application ID, timeouts, logging) while remaining cleanly extensible for future database-backed per-guild, per-module, and per-command settings.

## Decision
Implement strongly typed application configuration in `internal/config` with a stdlib `.env` parser where environment variables always override `.env`, production does not require `.env`, and `config.Secret` redacts credentials in `String()`, `GoString()`, and `slog.LogValuer`.

## Alternatives Considered
- Untyped `map[string]string` config or third-party config frameworks (Viper): Adds reflection and dependency weight without improving type safety.

## Benefits
- Compile-time typed durations (`time.Duration`) and Discord snowflakes (`snowflake.ID`).
- Credential redaction enforced at the type level.
- Clear boundary between application config, programmatic `commands.Config`, and future per-guild persistence.

## Trade-offs & Consequences
- New environment variables must be explicitly added to `config.Config`, `Load`, `Validate`, and `.env.example`.
