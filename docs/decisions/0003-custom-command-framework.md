# ADR-0003: Custom Command Framework

## Context
Astra needs strict control over command identity, programmatic policies, middleware pipelines, response lifecycles, concurrency bounds, and command synchronization.

## Decision
Build a custom command framework (`internal/framework/commands` and `internal/framework/interactions`) using Disgo's native `discord.ApplicationCommandCreate` types for Discord payloads rather than adopting a third-party command router.

## Alternatives Considered
- Using Disgo's `handler` subpackage directly: Less control over Astra's scoped middleware pipeline, programmatic `CommandConfig`, and future guild-level configuration hooks.

## Benefits
- No replacement DSL for Discord command schemas.
- Explicit separation between programmatic `CommandConfig` and future persistent per-guild settings.
- Canonical `commands.Key{Type, Name}` identity supporting slash, user, and message commands with identical names.

## Trade-offs & Consequences
- Astra owns and tests its own routing, subcommand path extraction, and sync planning logic.
