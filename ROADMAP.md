# Astra Roadmap

Astra is developed incrementally as a modular monolith in Go.

## Phase 1 — Core Foundation (Current)

- Repository infrastructure, CI, CodeQL, and documentation
- Typed configuration and structured logging
- Application lifecycle and Disgo gateway/REST integration
- Custom command framework, typed event dispatcher, scoped middleware, and module manager
- Custom `astra-cli` with scaffolding, compile-time registry generation, and 100% statement coverage enforcement
- Minimal demonstration command (`/ping`), event pipeline (`ready`), and middleware

## Future Phases (Planned, Not Yet Implemented)

- **Persistence & Guild Configuration**: Database abstraction and per-guild/module/command configuration overrides
- **Interaction Components**: Button, select-menu, modal, and autocomplete routers
- **Core Feature Modules**: Moderation, AutoMod, Security, Audit Logging, Tickets, Role Management
- **Community & Engagement Modules**: Leveling, Economy, Automation, Utilities, Integrations, Analytics
- **Observability**: Metrics, tracing, and operational health endpoints
