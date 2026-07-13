# Security policy

QueueFlight is under early development. Security issues should be reported
privately through GitHub private vulnerability reporting for this repository
once the repository is published. Do not open a public issue for a suspected
vulnerability and do not invent or send reports to an unlisted email address.

Never attach credentials, kubeconfigs, tokens, Secrets, raw production objects,
or unreviewed snapshots. A snapshot may contain Kubernetes Event messages, which
are user-controlled and can contain sensitive text.

The intended runtime security boundary is read-only Kubernetes API access to an
explicit field allowlist. A defect that performs mutation, collects prohibited
data, bypasses snapshot digest checks, or initializes live clients in offline
mode is security relevant.

