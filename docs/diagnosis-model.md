# Diagnosis model

QueueFlight describes current and recently observed state. It does not predict
when admission, autoscaling, preemption, scheduling, or startup will happen.

## Lifecycle stages

Every `Diagnosis` contains exactly these ten stages in this order:

| Stage | Question |
| --- | --- |
| `subject` | Was the requested Job or Workload collected? |
| `workload-creation` | Was the supported Job-to-Workload relationship verified? |
| `queue-resolution` | Is the LocalQueue → ClusterQueue path present and active? |
| `quota-reservation` | What does Kueue report about quota reservation and placement? |
| `admission-checks` | Are configured admission checks ready, pending, retrying, or rejected? |
| `controller-handoff` | Is the Workload admitted and a supported Job controller unsuspended? |
| `pod-scheduling` | Were owned Pods created and can kube-scheduler place them? |
| `container-startup` | Are current containers waiting or failing to start? |
| `running` | Is current execution active? |
| `terminal` | Did the Job or Pods succeed or fail? |

A stage state is `complete`, `waiting`, `blocked`, `not-started`, `active`, or
`unknown`. A later stage can remain `not-started` because an earlier prerequisite
has not completed; that is not an extra diagnosis.

## Outcomes

- `waiting`: current evidence shows a recognized non-terminal wait.
- `blocked`: current evidence shows a recognized blocker.
- `running`: current state shows execution is active.
- `succeeded`: current terminal evidence shows success.
- `failed`: current terminal evidence shows failure.
- `unknown`: the collected evidence does not support a safer conclusion.

The outcome is taken from the primary finding. A blocked, waiting, failed,
running, or successful outcome is still a successful CLI diagnosis and exits
`0`. Operational failures are separate and exit `1`.

## Stable reason codes

Reason codes are QueueFlight classifications, not copies of arbitrary upstream
message text.

| Family | Reason codes |
| --- | --- |
| Subject and lineage | `SubjectFound`, `WorkloadFound`, `WorkloadNotCreated`, `MultipleWorkloadsFound` |
| Queue resolution | `QueueResolved`, `QueueNameMissing`, `LocalQueueNotFound`, `LocalQueueInactive`, `ClusterQueueNotFound`, `ClusterQueueInactive` |
| Quota and placement | `QuotaReserved`, `WaitingForQuota`, `ExceedsMaxQuota`, `NoMatchingFlavor`, `TopologyPlacementFailed`, `WaitingForPreemptedWorkloads`, `PendingEvaluation`, `WaitingForPodsReady`, `QuotaMisconfigured`, `WorkloadSuspended`, `WorkloadEvicted`, `WorkloadPreempted` |
| Admission checks | `AdmissionChecksReady`, `AdmissionChecksPending`, `AdmissionCheckRetrying`, `AdmissionCheckRejected`, `QuotaReservedNotAdmitted` |
| Controller handoff | `JobUnsuspended`, `ControllerHandoffPending` |
| Pod scheduling | `PodsCreated`, `PodUnschedulable`, `InsufficientResources`, `UntoleratedTaint`, `NodeAffinityMismatch`, `TopologySpreadUnsatisfied`, `VolumeBindingFailed` |
| Startup and execution | `ImagePullFailed`, `ContainerStartPending`, `ContainerStartFailed`, `Running`, `Succeeded`, `Failed` |
| Fallback | `Unknown` |

Consumers should switch on reason codes and confidence, while still displaying
the linked evidence and limitations. New codes may be added within a future
schema version; unknown values must not be guessed into an existing category.

## Primary-finding precedence

QueueFlight creates every applicable finding, then selects one primary finding.
The selection order is:

1. current `Failed` or `Succeeded` terminal facts;
2. a terminal fact whose specific reason is unknown;
3. current Workload preemption or eviction;
4. blocked findings;
5. waiting findings;
6. current `Running`;
7. `Unknown`;
8. another active finding.

Within a group, the earliest lifecycle stage wins. A fixed reason ranking breaks
ties, followed by the stable finding ID. This prevents map order, API list
order, or Event order from changing the report.

Terminal and running state intentionally override old `FailedScheduling`
Events. Historical Events can remain evidence, but they cannot make a completed
Job look currently blocked.

## Conflicts and multiple Pods

QueueFlight can emit multiple findings. For mixed Pods it records all current
recognized blockers, selects the highest-ranked current blocker for the stage,
and retains the others as additional findings. It does not claim that one
blocked Pod explains every Pod.

When condition fields and Events disagree, structured current state controls
the lifecycle. Event-derived detail is supplementary and version-sensitive, and
kube-scheduler message parsing requires matching built-in scheduler identities.
When multiple Workloads have a verified controller relationship, QueueFlight
does not choose one; it reports `MultipleWorkloadsFound`.

## Unknown and limitations

`Unknown` is a deliberate result for absent or stale-generation conditions,
future upstream reason values, unrecognized message wording, inconclusive
collection states, unsupported owners, or a custom `Job.spec.managedBy`
controller handoff. It is not replaced with a plausible story. Directly
observed Pods can still provide scheduling and startup evidence when controller
handoff itself is unsupported.

For an unlabeled Job, observing `LocalQueue/default` follows the frozen v0.1
lookup algorithm but does not prove the queue existed or admission defaulting
ran when the Job was created. Reports using that fallback carry this temporal
limitation explicitly.

QueueFlight v0.1 does not collect Nodes, simulate kube-scheduler, or calculate
resource fragmentation. `InsufficientResources` means the newest relevant
`FailedScheduling` Event contained a recognized fragment; it does not prove a
cluster-wide capacity model.

See [evidence and confidence](evidence-and-confidence.md) for how every finding
states its derivation.
