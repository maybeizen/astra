# Changelog

All notable changes to Astra will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added
- Initial repository infrastructure, permanent agent rules (`.agents/rules/astra.md`), living technical reference (`AGENT.md`), and documentation templates.
- Core application foundation: typed environment configuration, structured `log/slog` logging, controlled application lifecycle, Disgo integration, and interaction response management.
- Internal modular framework: custom command registry and router, typed event dispatcher with descending numeric ordering, scoped pre-execution middleware pipeline (Global -> Category -> Command), and module lifecycle manager.
- Custom `astra-cli` developer tool with task runner, code scaffolding, AST-based compile-time registry generator, command synchronization, and strict 100% statement coverage enforcement.
- Demonstration implementations: `/ping` command, `ready` event pipeline (`001.go`, `002.go`), and global/category/command middleware examples.
- GitHub Actions CI, CodeQL security analysis, and Dependabot configuration.
