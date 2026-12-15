# Astra

[![CI](https://github.com/maybeizen/astra/actions/workflows/ci.yml/badge.svg?branch=dev)](https://github.com/maybeizen/astra/actions/workflows/ci.yml)
[![CodeQL](https://github.com/maybeizen/astra/actions/workflows/codeql.yml/badge.svg?branch=dev)](https://github.com/maybeizen/astra/actions/workflows/codeql.yml)
[![License](https://img.shields.io/badge/License-Apache_2.0-blue.svg)](./LICENSE)

**Astra** is an open-source, fully modular, self-hostable, multipurpose Discord bot written in Go using [`github.com/disgoorg/disgo`](https://github.com/disgoorg/disgo).

## Status

**Foundational Framework Phase** — Astra currently provides its core application architecture, custom command/event/middleware/module frameworks, compile-time registry generator, custom developer CLI (`astra-cli`), and minimal demonstration handlers (`/ping`, `ready` events, and scoped middleware).

End-user multipurpose feature modules (moderation, AutoMod, logging, tickets, leveling, economy, music, etc.) are **not yet implemented**; see [`ROADMAP.md`](./ROADMAP.md).

## Requirements

- **Go** `1.27.4` (or compatible Go 1.27+ toolchain)
- Optional local development tools: `golangci-lint`, `govulncheck`, `goimports`
- Optional `npm` (only for convenient script aliases in `package.json`; Astra has zero Node.js dependencies)

## Installation & Configuration

1. Clone the repository and switch to the `dev` branch:

   ```bash
   git clone https://github.com/maybeizen/astra.git
   cd astra
   git checkout dev
   ```

2. Copy `.env.example` to `.env` and set your Discord credentials:

   ```bash
   cp .env.example .env
   ```

   Environment variables always override values in `.env`. Production deployments do not require a `.env` file.

3. Validate your configuration (without connecting to Discord):

   ```bash
   go run ./cmd/astra-cli config validate
   ```

## Building & Running

Build both binaries:

```bash
go run ./cmd/astra-cli build --parallel
```

Or build individually:

```bash
go build -o bin/astra ./cmd/astra
go build -o bin/astra-cli ./cmd/astra-cli
```

Run Astra:

```bash
go run ./cmd/astra
```

## Testing & Verification

Run the full local verification suite (equivalent to CI):

```bash
go run ./cmd/astra-cli check
```

Individual commands:

```bash
go run ./cmd/astra-cli test --race
go run ./cmd/astra-cli test --coverage
go run ./cmd/astra-cli fmt --check
go run ./cmd/astra-cli vet
go run ./cmd/astra-cli lint
go run ./cmd/astra-cli security
go run ./cmd/astra-cli generate --check
```

Astra enforces **100% unit-test statement coverage** across all first-party executable Go code.

## CLI Usage (`astra-cli`)

`astra-cli` is Astra's standalone Go developer CLI:

- `astra-cli help` / `version` / `doctor`
- `astra-cli build [--target bot|cli] [--parallel]`
- `astra-cli run`
- `astra-cli test [--race] [--coverage] [--parallel] [--package <pkg>]`
- `astra-cli lint` / `fmt [--check]` / `vet` / `security` / `check`
- `astra-cli generate [--check]`
- `astra-cli new command <category> <name>`
- `astra-cli new event <event-name> [--order <n>]`
- `astra-cli new middleware <scope> <name> [--target <id>]`
- `astra-cli new module <name>`
- `astra-cli registry list` / `registry validate`
- `astra-cli commands list`
- `astra-cli commands sync --guild <id> [--dry-run] [--yes]`
- `astra-cli commands sync --global [--dry-run] [--yes]`
- `astra-cli config validate`
- `astra-cli clean`

Every command can also be invoked via `npm run cli -- <args>` if desired.

## Architecture

Astra is structured as a **modular monolith**:

- `cmd/astra` — Bot entry point
- `cmd/astra-cli` — Standalone developer CLI entry point
- `internal/app` — Application bootstrap and controlled lifecycle manager
- `internal/config` — Typed environment configuration
- `internal/logging` — Structured `log/slog` setup
- `internal/platform/discord` — Disgo client, gateway, REST, and interaction response lifecycle
- `internal/framework/` — Reusable command, event, middleware, interaction, and module frameworks
- `internal/commands/`, `internal/events/`, `internal/middleware/`, `internal/modules/` — Feature implementations
- `internal/registry/` — Deterministically generated compile-time registration manifest
- `internal/cli/` — CLI command router, task runner, AST registry generator, templates, and coverage analyzer
- `docs/decisions/` — Architecture Decision Records (ADRs)

See [`AGENT.md`](./AGENT.md) for the full living technical reference.

## Recommended GitHub Branch Protection (`main`)

Repository maintainers should configure branch protection rules for `main` in GitHub Settings:

- Require a pull request before merging (no direct pushes to `main`)
- Require status checks to pass before merging (`CI` and `CodeQL`)
- Require branches to be up to date before merging
- Restrict force-pushes and branch deletion

## Contributing

See [`CONTRIBUTING.md`](./CONTRIBUTING.md) and [`.agents/rules/astra.md`](./.agents/rules/astra.md).

## License

Licensed under the [Apache License 2.0](./LICENSE).
