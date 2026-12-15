---
trigger: always_on
description: Git branching, commit hygiene, and Conventional Commits rules for Astra.
---

# Git Workflow

- **Active branch**: All development MUST occur on the `dev` branch.
- **Protected production branch**: Never commit directly to `main`. Never automatically merge `dev` into `main`.
- **History safety**: Never force-push. Never rewrite existing Git history without explicit authorization. Never discard uncommitted user changes.
- **Branch verification**: Always verify the active branch (`git branch --show-current`) before making commits.
- **Granular commits**: Create regular, logically grouped commits after each coherent milestone. Every commit must leave the repository in a compiling, passing state.
- **Pre-commit verification**: Run relevant quality checks (formatting, vet, tests, coverage, registry check) before committing. Do not commit broken or failing code.
- **Remotes**: Do not push to a remote unless explicitly authorized.
- **Secrets**: Never commit `.env` files, Discord tokens, credentials, generated binaries (`bin/`), or local secrets.

## Conventional Commits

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
