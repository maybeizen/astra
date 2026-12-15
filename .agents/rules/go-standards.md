---
trigger: always_on
description: Idiomatic Go coding standards, type safety, error handling, and logging rules for Astra.
---

# Go Coding Standards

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
