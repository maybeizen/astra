---
trigger: always_on
description: Security, privacy, permission, and safe CLI/Discord execution rules for Astra.
---

# Security & Privacy Rules

- Fail closed on security-sensitive defaults.
- Perform permission checks before privileged operations.
- Request only required Discord gateway intents.
- Never expose stack traces, tokens, or internal error details to Discord users.
- Never interpolate untrusted input into shell commands; always use `exec.CommandContext` with explicit arguments.
- Validate all CLI arguments and generated paths to prevent path traversal and accidental overwrites.
- Require explicit confirmation for destructive or bulk remote Discord command synchronization.
