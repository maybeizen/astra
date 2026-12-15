---
trigger: always_on
description: Permanent engineering, Git, Go, architecture, testing, documentation, and security rules for Astra.
---

# Astra — Permanent Agent & Development Rules

This document defines permanent, non-negotiable engineering rules for all coding agents and contributors working in `github.com/maybeizen/astra`.

> **Mandatory First Step**: Before starting any implementation work, read [`AGENT.md`](../../AGENT.md) to understand the current architecture, conventions, implemented systems, and pending work.

---

## 1. Git Workflow

- **Active branch**: All development MUST occur on the `dev` branch.
- **Protected production branch**: Never commit directly to `main`. Never automatically merge `dev` into `main`.
- **History safety**: Never force-push. Never rewrite existing Git history without explicit authorization. Never discard uncommitted user changes.
- **Branch verification**: Always verify the active branch (`git branch --show-current`) before making commits.
- **Granular commits**: Create regular, logically grouped commits after each coherent milestone. Every commit must leave the repository in a compiling, passing state.
- **Pre-commit verification**: Run relevant quality checks (formatting, vet, tests, coverage, registry check) before committing. Do not commit broken or failing code.
- **Remotes**: Do not push to a remote unless explicitly authorized.
- **Secrets**: Never commit `.env` files, Discord tokens, credentials, generated binaries (`bin/`), or local secrets.

### Conventional Commits

Use Conventional Commits for all commit messages:

- `feat(scope): description`
- `fix(scope): description`
- `refactor(scope): description`
- `test(scope): description`
- `docs(scope): description`
- `build(scope): description`
- `ci(scope): description`
- `chore(scope): description`
- `perf(scope): description`

---

## 2. Go Coding Standards

Follow idiomatic Go conventions and official Go best practices:

- Maintain strong, compile-time type safety.
- Avoid unnecessary use of `any` / `interface{}` and unnecessary reflection.
- Never use untyped maps as substitutes for well-defined domain structures.
- Use generics only when they improve type safety or eliminate meaningful duplication.
- Use descriptive names and small, focused packages.
- Prefer composition over unnecessary abstractions.
- Define interfaces near their consumers; accept interfaces and return concrete types where appropriate.
- Use explicit dependency injection; avoid global mutable state, hidden dependencies, and unnecessary singletons.
- Avoid import cycles and generic `utils`, `helpers`, or `common` dumping-ground packages.
- Use early returns to minimize nesting.
- Handle every meaningful error; never silently discard errors. Wrap errors with context (`%w`) and use `errors.Is` / `errors.As`.
- Never use `panic` for normal control flow. Never call `os.Exit` from reusable packages.
- Propagate `context.Context` for I/O, cancellation, deadlines, and request lifecycles.
- Use `log/slog` for structured logging. Never log secrets, tokens, or sensitive response bodies.
- Document exported APIs and non-obvious behavior.
- Format all Go source consistently with `gofmt` and `goimports`.

---

## 3. Architecture Rules

- Astra is a **modular monolith**. Every feature domain has explicit boundaries, dependencies, configuration, and responsibilities.
- Adding a new command, event handler, middleware, or module must not require editing core framework code or application bootstrap wiring.
- Registration uses deterministic compile-time Go code generation (`astra-cli generate`). Never use runtime Go source loading, dynamic plugins, or uncontrolled `init()` side effects.
- Keep application-level configuration separate from future per-guild configuration, and keep programmatic `CommandConfig` distinct from persistent guild settings.
- Use Disgo (`github.com/disgoorg/disgo`) native types for Discord API definitions, interactions, events, and REST calls. Consult installed Disgo docs/source before using APIs.
- Apply explicit deadlines, bounded concurrency (`golang.org/x/sync/errgroup` or bounded pools), and graceful shutdown to all background work.

---

## 4. Testing & Coverage Requirements

- **100% unit-test statement coverage** is required across all first-party executable Go code.
- Coverage is verified with `go test -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...` and enforced via `astra-cli test --coverage` using exact covered vs. total statement counts.
- Never manipulate, round, or selectively exclude packages or files to bypass coverage enforcement without explicit documented approval.
- Write meaningful behavioral tests covering happy paths, invalid inputs, error propagation, timeouts, cancellation, concurrency (`-race`), boundary conditions, and cleanup.
- Tests must never require live Discord credentials or network access.

---

## 5. Living Documentation Rule (`AGENT.md`)

At the conclusion of every completed feature, architectural change, significant refactor, or infrastructure modification:

1. Review `AGENT.md`.
2. Update all affected sections to accurately reflect the current state.
3. Remove outdated or incorrect information.
4. Document newly introduced systems, commands, and architectural contracts.
5. Include the updated `AGENT.md` in the associated Git commit.

A task is **not complete** until `AGENT.md` is up to date. Do not turn `AGENT.md` into a changelog; historical entries belong in Git history and `CHANGELOG.md`.

---

## 6. Security & Privacy Rules

- Fail closed on security-sensitive defaults.
- Perform permission checks before privileged operations.
- Request only required Discord gateway intents.
- Never expose stack traces, tokens, or internal error details to Discord users.
- Never interpolate untrusted input into shell commands; always use `exec.CommandContext` with explicit arguments.
- Validate all CLI arguments and generated paths to prevent path traversal and accidental overwrites.
- Require explicit confirmation for destructive or bulk remote Discord command synchronization.
