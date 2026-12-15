---
trigger: always_on
description: Modular monolith, compile-time registration, Disgo usage, and concurrency architecture rules for Astra.
---

# Architecture Rules

- Astra is a **modular monolith**. Every feature domain has explicit boundaries, dependencies, configuration, and responsibilities.
- Adding a new command, event handler, middleware, or module must not require editing core framework code or application bootstrap wiring.
- Registration uses deterministic compile-time Go code generation (`astra-cli generate`). Never use runtime Go source loading, dynamic plugins, or uncontrolled `init()` side effects.
- Keep application-level configuration separate from future per-guild configuration, and keep programmatic `CommandConfig` distinct from persistent guild settings.
- Use Disgo (`github.com/disgoorg/disgo`) native types for Discord API definitions, interactions, events, and REST calls. Consult installed Disgo docs/source before using APIs.
- Apply explicit deadlines, bounded concurrency (`golang.org/x/sync/errgroup` or bounded pools), and graceful shutdown to all background work.
