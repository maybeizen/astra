---
trigger: always_on
description: Mandatory AGENT.md onboarding read and living documentation update rules for Astra.
---

# Living Documentation (`AGENT.md`)

> **Mandatory First Step**: Before starting any implementation work, read [`AGENT.md`](../../AGENT.md) to understand the current architecture, conventions, implemented systems, and pending work.

At the conclusion of every completed feature, architectural change, significant refactor, or infrastructure modification:

1. Review [`AGENT.md`](../../AGENT.md).
2. Update all affected sections to accurately reflect the current state.
3. Remove outdated or incorrect information.
4. Document newly introduced systems, commands, and architectural contracts.
5. Include the updated `AGENT.md` in the associated Git commit.

A task is **not complete** until `AGENT.md` is up to date. Do not turn `AGENT.md` into a changelog; historical entries belong in Git history and `CHANGELOG.md`.
