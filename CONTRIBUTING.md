# Contributing to Astra

Thank you for your interest in contributing to Astra!

## Branching & Pull Requests

- All development happens on the `dev` branch.
- Never commit directly to `main`.
- Fork or branch from `dev`, and open pull requests targeting `dev`.
- Use [Conventional Commits](https://www.conventionalcommits.org/) (`feat(scope): ...`, `fix(scope): ...`, `docs(scope): ...`, etc.).

## Code Quality Requirements

Before opening a pull request, ensure all checks pass:

```bash
go run ./cmd/astra-cli check
```

Specifically:
- Code is formatted with `gofmt` / `goimports`.
- Generated registries are up to date (`go run ./cmd/astra-cli generate --check`).
- `go vet ./...` and `golangci-lint` report zero issues.
- All unit tests pass with `-race`.
- First-party executable Go code maintains **100% statement coverage**.
- `AGENT.md` is updated to reflect any architectural, framework, or CLI changes.

See [`.agents/rules/astra.md`](./.agents/rules/astra.md) for permanent engineering rules and [`AGENT.md`](./AGENT.md) for the current technical reference.
