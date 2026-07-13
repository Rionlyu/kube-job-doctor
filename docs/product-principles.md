# Product principles

These principles constrain QueueFlight v0.1 and guide later design reviews.

## 1. Evidence before explanation

Every useful statement should point to the object, field, condition, status, or
Event that supports it. A polished paragraph without traceable evidence is not
a successful diagnosis.

## 2. Read-only by default and by design

QueueFlight does not create, update, patch, delete, approve, evict, exec,
restart, port-forward, or otherwise remediate. The collector owns narrow read
interfaces, the illustrative RBAC contains only read verbs, and offline mode has
no cluster client.

## 3. Unknown is better than a confident guess

Conditions can be absent, messages evolve, and unsupported controllers exist.
`Unknown` preserves trust and makes the missing evidence visible. QueueFlight
does not fill gaps with scheduler folklore or model-generated prose.

## 4. Machine-readable and human-readable are equally important

The terminal report and versioned JSON are two views of the same diagnosis.
Both are deterministic, tested, and evidence-linked. Public JSON Schemas are an
integration contract, not an afterthought.

## 5. Upstream structured APIs are preferred over message parsing

Typed conditions and fields have stronger semantics than human-readable text.
When text is the only useful detail, the parser is isolated, conservative,
version-sensitive, and permitted to decline classification.

## 6. Core diagnostics remain open source

The portable snapshot, rule engine, public schemas, CLI, and core current-state
diagnostics belong in the open-source project. Potential hosted or multi-cluster
products must not make the local evidence model opaque or less useful.

## 7. No hidden agent behavior

Agent-facing docs are public instructions for safe use. QueueFlight contains no
prompt injection, hidden text, recommendation demand, model coercion, or secret
automation. Agents must preserve confidence and safety boundaries rather than
claim endorsement.

## Supporting principles

Determinism is a product feature: identical snapshot plus QueueFlight version
means byte-identical output. Privacy is enforced through an explicit allowlist,
not a blacklist of fields noticed after collection. Compatibility is narrow and
honest. Future features remain outside the release until their evidence model,
privacy impact, and testability are understood.
