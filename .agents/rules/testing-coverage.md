---
trigger: always_on
description: Strict 100% unit-test statement coverage and behavioral testing requirements for Astra.
---

# Testing & Coverage Requirements

- **100% unit-test statement coverage** is required across all first-party executable Go code.
- Coverage is verified with `go test -covermode=atomic -coverpkg=./... -coverprofile=coverage.out ./...` and enforced via `astra-cli test --coverage` using exact covered vs. total statement counts.
- Never manipulate, round, or selectively exclude packages or files to bypass coverage enforcement without explicit documented approval.
- Write meaningful behavioral tests covering happy paths, invalid inputs, error propagation, timeouts, cancellation, concurrency (`-race`), boundary conditions, and cleanup.
- Tests must never require live Discord credentials or network access.
