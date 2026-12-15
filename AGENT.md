# Astra — Living Technical Reference

> Authoritative, up-to-date technical reference for the current state of **Astra** (`github.com/maybeizen/astra`). Updated with every completed milestone.

## 1. Project Overview

**Astra** is an open-source, modular, self-hostable, multipurpose Discord bot written in Go using [`github.com/disgoorg/disgo`](https://github.com/disgoorg/disgo).

- **Repository**: `https://github.com/maybeizen/astra`
- **Go Module**: `github.com/maybeizen/astra`
- **Development Branch**: `dev`
- **Production Branch**: `main`

## 2. Current Development Stage

**Core Foundation Complete (Phases 1–6)**

The modular monolith foundation, Disgo platform integration, custom command/event/middleware/module frameworks, AST-based compile-time registry generator, standalone `astra-cli`, minimal demonstration handlers (`/ping`, `ready` events, scoped middleware), CI/CodeQL workflows, and ADRs are implemented and verified with 100% unit-test statement coverage.

End-user multipurpose feature modules (moderation, AutoMod, logging, tickets, leveling, economy, music, etc.) and persistence/guild configuration are planned for future phases.

## 3. Technology Stack & Pinned Versions

| Component | Version | Purpose |
| :--- | :--- | :--- |
| Go | `1.27.4` | Primary language & toolchain |
| `github.com/disgoorg/disgo` | `v0.20.0` | Discord API (gateway, REST, interactions, events) |
| `github.com/disgoorg/snowflake/v2` | `v2.0.3` | Discord snowflake IDs |
| `golang.org/x/sync` | `v0.25.0` | Structured bounded concurrency (`errgroup`) |
| `golangci-lint` | `v2.16.0` | Static analysis (CI & local) |
| `govulncheck` | `v1.11.0` | Vulnerability scanning (CI & local) |

## 4. Architecture & Directory Structure

```text
astra/
├── .github/
│   ├── ISSUE_TEMPLATE/
│   ├── workflows/
│   │   ├── ci.yml
│   │   └── codeql.yml
│   ├── dependabot.yml
│   └── PULL_REQUEST_TEMPLATE.md
├── cmd/
│   ├── astra/              # Minimal Discord bot entry point (+ --sync mode)
│   └── astra-cli/          # Standalone Go developer CLI entry point
├── docs/
│   └── decisions/          # Architecture Decision Records (ADR-0001..0011)
├── internal/
│   ├── app/                # Application bootstrap, DI wiring, lifecycle, sync
│   ├── apperr/             # Typed error categories & safe user-facing messages
│   ├── cli/
│   │   ├── commands/       # Modular CLI subcommand router & commands
│   │   ├── coverage/       # Exact statement coverage analyzer
│   │   ├── generator/      # AST-based compile-time registry generator
│   │   ├── runner/         # Sequential/parallel task runner & root discovery
│   │   └── templates/      # Validated Go code scaffolding templates
│   ├── commands/
│   │   └── general/        # /ping demonstration command
│   ├── config/             # Typed environment + optional .env configuration
│   ├── events/
│   │   └── ready/          # Numbered ready event pipeline (002.go -> 001.go)
│   ├── framework/
│   │   ├── commands/       # Command model, Config, Registry, Discord Syncer
│   │   ├── events/         # Generic Handler[E], Dispatcher, Disgo listeners
│   │   ├── interactions/   # Command interaction Router, deadlines, recovery
│   │   ├── middleware/     # Global -> Category -> Command validation pipeline
│   │   └── modules/        # Module contract, dependency resolver, lifecycle
│   ├── logging/            # Structured log/slog setup & contextual helpers
│   ├── middleware/
│   │   ├── global/         # global.command_policy (priority 100, mandatory)
│   │   ├── category/       # category.general_context_guard (priority 50)
│   │   └── command/        # command.ping_audit (priority 10)
│   ├── platform/
│   │   └── discord/        # Disgo client, gateway, centralized ResponseManager
│   └── registry/
│       └── registry_gen.go # Generated compile-time registration manifest
```

## 5. Implemented Systems

- **Typed Configuration (`internal/config`)**: Strongly typed fields (`Secret` with redaction, `snowflake.ID`, `time.Duration`, enums), stdlib `.env` loader (env vars always override `.env`; `.env` not required in production).
- **Structured Logging & Errors (`internal/logging`, `internal/apperr`)**: `log/slog` text/JSON formats, contextual tags, 9 typed error categories, safe user-facing error messages that never leak stack traces or secrets.
- **Disgo Platform & Interaction Responses (`internal/platform/discord`)**: Minimal-intent Disgo client wrapper and concurrency-safe `ResponseManager` preventing double-acknowledgment and handling initial, deferred, edited, follow-up, and error responses.
- **Application Lifecycle (`internal/app`)**: Registry bootstrap, cross-registry validation, freezing, topological module init with rollback on failure, `signal.NotifyContext` shutdown within `ASTRA_SHUTDOWN_TIMEOUT`.
- **Command Framework (`internal/framework/commands`, `internal/framework/interactions`)**: Native Disgo `ApplicationCommandCreate` payloads, canonical `Key{Type, Name}`, programmatic `Config`, subcommand/group path extraction, per-command concurrency bounds, panic recovery, `ExecutionHook`, and safe `PlanSync`/`ApplySync` (requiring explicit confirmation for global or destructive sync).
- **Typed Event Framework (`internal/framework/events`)**: Generic `Handler[E]`, descending numeric order (`010` -> `002` -> `001`), sequential per-event execution, bounded async worker pool across events, `ErrorPolicyStop`/`Continue`/`Retry`, panic recovery, and minimal required gateway intent aggregation.
- **Scoped Middleware (`internal/framework/middleware`)**: `Global -> Category -> Command` pre-execution pipeline sorted by descending priority within each scope, short-circuiting on rejection or cancellation.
- **Module Manager (`internal/framework/modules`)**: Dependency resolution, cycle detection, deterministic topological init and reverse shutdown, plus `GuildEnablementChecker` extension point.
- **Compile-Time Registry Generator (`internal/cli/generator`)**: AST discovery of exported zero-arg constructors into `internal/registry/registry_gen.go`, verified for freshness in CI (`astra-cli generate --check`).
- **Custom CLI (`cmd/astra-cli`, `internal/cli/`)**: Standalone developer CLI with task runner, scaffolding, registry inspection, command sync delegation, and exact statement coverage enforcement.

## 6. Available CLI Commands

- `astra-cli help` / `version` / `doctor`
- `astra-cli build [--target bot|cli|all] [--parallel]`
- `astra-cli run`
- `astra-cli test [--race] [--coverage] [--html] [--parallel] [--package <pkg>]`
- `astra-cli lint` / `fmt [--check]` / `vet` / `security` / `check`
- `astra-cli generate [--check]`
- `astra-cli new command <category> <name> [--dry-run]`
- `astra-cli new event <event-name> [--order <n>] [--dry-run]`
- `astra-cli new middleware <scope> <name> [--target <cat>] [--dry-run]`
- `astra-cli new module <name> [--dry-run]`
- `astra-cli registry list` / `registry validate`
- `astra-cli commands list`
- `astra-cli commands sync --guild <id> [--dry-run] [--yes]`
- `astra-cli commands sync --global [--dry-run] [--yes]`
- `astra-cli config validate`
- `astra-cli clean`

## 7. Conventions

- **Commands**: `internal/commands/<category>/<name>.go` exporting `func <Name>() commands.Command`.
- **Events**: `internal/events/<event_name>/<NNN>.go` exporting `func Handler<NNN>() events.Handler[*disgoevents.<Type>]`. Executed sequentially in descending numeric order.
- **Middleware**: `internal/middleware/<scope>/<name>.go` (`global`, `category`, `command`) exporting `func <Name>() middleware.Registration`.
- **Modules**: `internal/modules/<name>/<name>.go` exporting `func <Name>() modules.Module`.
- **Registration**: Always run `go run ./cmd/astra-cli generate` after adding/removing components; never edit `internal/registry/registry_gen.go` manually.

## 8. Testing Requirements

- Strict **100% unit-test statement coverage** enforced by exact statement counts (`go run ./cmd/astra-cli test --race --coverage`).
- Zero data races (`-race`), zero `go vet` / `golangci-lint` issues, and `govulncheck` clean.
- No tests may require live Discord credentials or network access.

## 9. Important Architecture Decisions

See [`docs/decisions/`](./docs/decisions/) (`0001` through `0011`).

## 10. Known Limitations & Technical Debt

- Live Discord gateway connectivity and remote command synchronization cannot be executed in offline CI without Discord credentials; they are verified via unit tests and fake transports/REST clients.
- GitHub Actions CI and CodeQL workflows have not yet executed remotely on GitHub until pushed.
- Supported event listener wiring currently covers `ready`, `message_create`, and `guild_member_join`; additional Disgo event types will be added as feature modules require them.

## 11. Development Commands

- Full verification: `go run ./cmd/astra-cli check` (or `npm run check`)
- Tests + race + 100% coverage: `go run ./cmd/astra-cli test --race --coverage`
- Build bot & CLI: `go run ./cmd/astra-cli build --parallel`
- Scaffold new command: `go run ./cmd/astra-cli new command <category> <name>`

## 12. Pending Implementation Work (Next Phases)

- Persistent database layer and per-guild/module/command configuration overrides
- Component interaction routers (buttons, select menus, modals, autocomplete)
- First multipurpose feature modules (Moderation, AutoMod, Audit Logging, Tickets, Utilities)
