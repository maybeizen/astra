# ADR-0002: Disgo Selection

## Context
Astra requires a modern, actively maintained Go Discord API library supporting slash commands, context menus, gateway events, REST rate-limit handling, and typed interactions.

## Decision
Use `github.com/disgoorg/disgo` (`v0.20.0`) as Astra's Discord gateway, REST, and native Discord type library.

## Alternatives Considered
- `bwmarrin/discordgo`: Older API design with weaker typing for modern interaction payloads.
- Custom Discord gateway/REST implementation: Unnecessary maintenance burden.

## Benefits
- Strong native Go types for `ApplicationCommandCreate`, interactions, gateway intents, and typed event listeners.
- Built-in rate limiting and structured `log/slog` integration.

## Trade-offs & Consequences
- Astra wraps Disgo behind narrow platform interfaces (`internal/platform/discord`) so core framework logic remains testable without live Discord connections.
