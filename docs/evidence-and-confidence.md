# Evidence and confidence

Every QueueFlight finding names one of five confidence classes and links to one
or more evidence records. Confidence describes derivation, not severity or the
probability that an outcome will persist.

## `structured`

The statement comes from an explicit typed API field or condition.

Examples:

- `Workload.status.conditions[type=Admitted]` is `True`;
- `Job.spec.suspend` is `false`;
- a Workload admission check state is `Rejected`;
- a Job `Complete=True` condition is present.

Structured evidence is preferred over message parsing, but it is still a
current-state observation rather than a future guarantee.

## `observed`

The statement comes from directly seeing an object, relationship, absence, or
current status that is not itself a typed condition claim.

Examples:

- the requested Job exists;
- an exact LocalQueue read returned not found;
- one Workload controller owner matches the Job UID;
- no UID-owned Pods were observed in the completed collection.

Absence is scoped to the evidence time. `observed` does not mean the object can
never appear later.

## `message-derived`

The statement is a conservative classification of human-readable upstream
text. The exact Event or condition evidence is preserved, and the evidence has
`versionSensitive: true`.

Example:

```text
0/4 nodes are available: 4 Insufficient nvidia.com/gpu.
```

This can yield `InsufficientResources` with the resource name as an attribute.
It cannot yield a fragmentation claim or a scheduler simulation. QueueFlight
parses it only when Pod and Event identities indicate the built-in scheduler.
If identity is missing/custom or wording does not match an inspected allowlist,
QueueFlight keeps observed evidence and uses `PodUnschedulable` or `Unknown`
rather than inventing a subcategory.

Redacting Event messages removes the text required for some subcategories.
That privacy choice can intentionally reduce diagnostic specificity.

## `inferred`

The statement combines multiple observed facts without claiming an upstream
field says it directly.

Example: a Job UID label query and verified owner-reference fallback both find
no matching Workload, so QueueFlight can conservatively report that no verified
Workload was observed. It cannot predict whether a controller will create one.

Inference is used sparingly and always includes a limitation when time or
future behavior matters.

## `unknown`

The available data cannot safely support a more specific statement.

Examples include an unrecognized future Kueue reason, a missing current
condition, a collection state that is neither proven found nor absent, or an
unsupported controller owner. Unknown is better than a confident guess.

## Evidence records

An evidence record contains:

- a stable local ID such as `e009`;
- the source object's API version, kind, namespace, name, and optional UID;
- a category (`condition`, `status`, `spec`, `event`, `relationship`, or
  `observation`);
- the exact field or condition selector;
- its normalized value and observation time when available;
- raw upstream reason/message text when applicable;
- confidence and the version-sensitive flag.

Findings list `evidenceIds`, and stage assessments can link the same records.
The renderer refuses a report with a missing or duplicate evidence link or a
missing primary finding.

## Guidance for consumers

Do not collapse confidence into a numeric score. Preserve the enum in tickets,
automation, and support summaries. Quote the linked structured field for
`structured`; say “observed at collection time” for `observed`; explicitly say
“parsed from a version-sensitive message” for `message-derived`; retain the
stated limitation for `inferred`; and do not elaborate an `unknown` finding
beyond its evidence.

Severity is separate. A high-impact finding can be message-derived, and a
structured fact can merely be informational.
