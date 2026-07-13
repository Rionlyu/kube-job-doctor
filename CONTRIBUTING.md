# Contributing to QueueFlight

QueueFlight is in early development. Contributions should preserve its
read-only, evidence-first, deterministic, and privacy-minimizing design.

Before opening a change:

1. Read AGENTS.md and the v0.1 execution plan.
2. Discuss broad scope changes in an issue before implementation.
3. Add focused tests for behavior changes.
4. Run the repository verification targets.
5. Describe any collection allowlist or public-schema impact explicitly.

Use semantic commit subjects. Keep commits buildable and testable. Do not add
cluster mutation, Secrets or Pod-log access, Node collection, telemetry, hidden
agent instructions, or production-readiness claims.

Sanitized diagnostic scenarios are welcome. Never submit kubeconfigs,
credentials, Secrets, raw production object dumps, commands, arguments, or
environment variables. Event messages can be sensitive; inspect or redact them.

By contributing, you agree that your contribution is licensed under Apache-2.0.

