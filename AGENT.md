# Astra — Living Technical Reference

> Authoritative, up-to-date technical reference for the current state of **Astra** (`github.com/maybeizen/astra`). Updated with every completed milestone.

## 1. Project Overview

**Astra** is an open-source, modular, self-hostable, multipurpose Discord bot written in Go using [`github.com/disgoorg/disgo`](https://github.com/disgoorg/disgo).

- **Repository**: `https://github.com/maybeizen/astra`
- **Go Module**: `github.com/maybeizen/astra`
- **Development Branch**: `dev`
- **Production Branch**: `main`

## 2. Current Development Stage

**Phase 1 — Repository Infrastructure (In Progress)**

Repository scaffolding, Go module initialization, permanent development rules, and documentation templates are being established.

## 3. Technology Stack & Pinned Versions

| Component | Version | Purpose |
| :--- | :--- | :--- |
| Go | `1.27.4` | Primary language & toolchain |
| `github.com/disgoorg/disgo` | `v0.20.0` | Discord API (gateway, REST, interactions, events) |
| `github.com/disgoorg/snowflake/v2` | `v2.0.3` | Discord snowflake IDs |
| `golang.org/x/sync` | `v0.25.0` | Structured concurrency (`errgroup`) |

## 4. Architecture & Directory Structure

*(Will be updated as Phase 2–5 packages are implemented.)*

## 5. Implemented Systems

- Repository infrastructure, Git workflow (`dev` branch), Go module (`go.mod`), and documentation standards.

## 6. Available CLI Commands

*(Pending Phase 4 implementation.)*

## 7. Conventions

- **Commands**: Independent Go files under `internal/commands/<category>/<name>.go` using native Disgo `discord.ApplicationCommandCreate` definitions.
- **Events**: Numbered Go files under `internal/events/<event_name>/<NNN>.go`, executed sequentially in descending numeric priority order.
- **Middleware**: Pre-execution validation pipeline across Global -> Category -> Command scopes, descending priority within each scope.
- **Modules**: Modular monolith feature units managed with dependency resolution and deterministic lifecycle hooks.
- **Configuration**: Typed environment configuration (`.env` optional in development; environment variables override `.env`).

## 8. Testing Requirements

- Strict **100% unit-test statement coverage** across all first-party executable Go code.
- Race detection (`go test -race ./...`), `go vet ./...`, `golangci-lint`, `govulncheck`, and stale-registry checks.

## 9. Important Architecture Decisions

See `docs/decisions/` for Architecture Decision Records (ADRs).

## 10. Known Limitations & Technical Debt

- Core application foundation, framework, CLI, and demonstration handlers are pending Phases 2–6.

## 11. Development Commands

- `go test ./...`
- `go vet ./...`

## 12. Pending Implementation Work

- Phase 2: Typed config, structured logging, application lifecycle, Disgo platform wrapper, interaction response manager.
- Phase 3: Command framework & router, typed event framework & dispatcher, scoped middleware pipeline, module manager.
- Phase 4: Custom `astra-cli`, task runner, scaffolding generators, AST-based compile-time registry generator, strict coverage checker.
- Phase 5: `/ping` command, `ready` event handlers (`001.go`, `002.go`), example global/category/command middleware.
- Phase 6: 100% statement coverage verification, race/lint/security checks, CI & CodeQL workflows, final documentation.
