# Security Policy

## Supported Versions

Astra is currently in its foundational pre-release development phase (`0.x` on the `dev` branch). Formal version support policies will be published once the first stable release is tagged.

## Reporting a Vulnerability

Please **do not** report security vulnerabilities through public GitHub issues.

Instead, use GitHub's private vulnerability reporting feature on the [Astra repository](https://github.com/maybeizen/astra/security/advisories/new) if enabled, or contact the repository owner directly through their GitHub profile.

Please include:
- A clear description of the vulnerability and its potential impact.
- Steps to reproduce or a proof-of-concept.
- Any suggested remediation if known.

## Security Practices

- Never commit Discord tokens, `.env` files, or credentials.
- Automated static analysis (CodeQL), `golangci-lint`, and `govulncheck` run in CI.
