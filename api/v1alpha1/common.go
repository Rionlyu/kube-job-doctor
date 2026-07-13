package v1alpha1

const (
	// APIVersion is the serialized API group and version for QueueFlight v0.1.
	APIVersion = "queueflight.dev/v1alpha1"
	// SchemaVersion identifies the v0.1 document schema.
	SchemaVersion = "v1alpha1"
	// DiagnosisKind is the kind discriminator for a diagnosis document.
	DiagnosisKind = "Diagnosis"
	// SnapshotKind is the kind discriminator for a snapshot document.
	SnapshotKind = "WorkloadSnapshot"
	// DigestAlgorithmSHA256 is the only snapshot digest algorithm in v0.1.
	DigestAlgorithmSHA256 = "sha256"
)

// Outcome is the overall current outcome of a diagnosis.
type Outcome string

const (
	OutcomeWaiting   Outcome = "waiting"
	OutcomeBlocked   Outcome = "blocked"
	OutcomeRunning   Outcome = "running"
	OutcomeSucceeded Outcome = "succeeded"
	OutcomeFailed    Outcome = "failed"
	OutcomeUnknown   Outcome = "unknown"
)

// LifecycleStage identifies a canonical point in the QueueFlight lifecycle.
type LifecycleStage string

const (
	StageSubject           LifecycleStage = "subject"
	StageWorkloadCreation  LifecycleStage = "workload-creation"
	StageQueueResolution   LifecycleStage = "queue-resolution"
	StageQuotaReservation  LifecycleStage = "quota-reservation"
	StageAdmissionChecks   LifecycleStage = "admission-checks"
	StageControllerHandoff LifecycleStage = "controller-handoff"
	StagePodScheduling     LifecycleStage = "pod-scheduling"
	StageContainerStartup  LifecycleStage = "container-startup"
	StageRunning           LifecycleStage = "running"
	StageTerminal          LifecycleStage = "terminal"
	StageUnknown           LifecycleStage = "unknown"
)

// LifecycleStages returns the stable lifecycle display order.
func LifecycleStages() []LifecycleStage {
	return []LifecycleStage{
		StageSubject,
		StageWorkloadCreation,
		StageQueueResolution,
		StageQuotaReservation,
		StageAdmissionChecks,
		StageControllerHandoff,
		StagePodScheduling,
		StageContainerStartup,
		StageRunning,
		StageTerminal,
	}
}

// StageState is the current state of a lifecycle stage.
type StageState string

const (
	StageStateComplete   StageState = "complete"
	StageStateWaiting    StageState = "waiting"
	StageStateBlocked    StageState = "blocked"
	StageStateNotStarted StageState = "not-started"
	StageStateActive     StageState = "active"
	StageStateUnknown    StageState = "unknown"
)

// Confidence identifies how a statement was derived.
type Confidence string

const (
	ConfidenceStructured     Confidence = "structured"
	ConfidenceObserved       Confidence = "observed"
	ConfidenceMessageDerived Confidence = "message-derived"
	ConfidenceInferred       Confidence = "inferred"
	ConfidenceUnknown        Confidence = "unknown"
)

// Severity describes operational importance, not certainty.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// DiagnosisSource identifies how the snapshot used for diagnosis was obtained.
type DiagnosisSource string

const (
	DiagnosisSourceLive     DiagnosisSource = "live"
	DiagnosisSourceSnapshot DiagnosisSource = "snapshot"
)

// ReasonCode is a stable QueueFlight classification, distinct from raw
// Kubernetes or Kueue reason strings.
type ReasonCode string

const (
	ReasonSubjectFound                 ReasonCode = "SubjectFound"
	ReasonWorkloadFound                ReasonCode = "WorkloadFound"
	ReasonWorkloadNotCreated           ReasonCode = "WorkloadNotCreated"
	ReasonMultipleWorkloadsFound       ReasonCode = "MultipleWorkloadsFound"
	ReasonQueueResolved                ReasonCode = "QueueResolved"
	ReasonQueueNameMissing             ReasonCode = "QueueNameMissing"
	ReasonLocalQueueNotFound           ReasonCode = "LocalQueueNotFound"
	ReasonLocalQueueInactive           ReasonCode = "LocalQueueInactive"
	ReasonClusterQueueNotFound         ReasonCode = "ClusterQueueNotFound"
	ReasonClusterQueueInactive         ReasonCode = "ClusterQueueInactive"
	ReasonQuotaReserved                ReasonCode = "QuotaReserved"
	ReasonWaitingForQuota              ReasonCode = "WaitingForQuota"
	ReasonExceedsMaxQuota              ReasonCode = "ExceedsMaxQuota"
	ReasonNoMatchingFlavor             ReasonCode = "NoMatchingFlavor"
	ReasonTopologyPlacementFailed      ReasonCode = "TopologyPlacementFailed"
	ReasonWaitingForPreemptedWorkloads ReasonCode = "WaitingForPreemptedWorkloads"
	ReasonPendingEvaluation            ReasonCode = "PendingEvaluation"
	ReasonWaitingForPodsReady          ReasonCode = "WaitingForPodsReady"
	ReasonQuotaMisconfigured           ReasonCode = "QuotaMisconfigured"
	ReasonWorkloadSuspended            ReasonCode = "WorkloadSuspended"
	ReasonAdmissionChecksReady         ReasonCode = "AdmissionChecksReady"
	ReasonAdmissionChecksPending       ReasonCode = "AdmissionChecksPending"
	ReasonAdmissionCheckRetrying       ReasonCode = "AdmissionCheckRetrying"
	ReasonAdmissionCheckRejected       ReasonCode = "AdmissionCheckRejected"
	ReasonQuotaReservedNotAdmitted     ReasonCode = "QuotaReservedNotAdmitted"
	ReasonJobUnsuspended               ReasonCode = "JobUnsuspended"
	ReasonControllerHandoffPending     ReasonCode = "ControllerHandoffPending"
	ReasonPodsCreated                  ReasonCode = "PodsCreated"
	ReasonPodUnschedulable             ReasonCode = "PodUnschedulable"
	ReasonInsufficientResources        ReasonCode = "InsufficientResources"
	ReasonUntoleratedTaint             ReasonCode = "UntoleratedTaint"
	ReasonNodeAffinityMismatch         ReasonCode = "NodeAffinityMismatch"
	ReasonTopologySpreadUnsatisfied    ReasonCode = "TopologySpreadUnsatisfied"
	ReasonVolumeBindingFailed          ReasonCode = "VolumeBindingFailed"
	ReasonImagePullFailed              ReasonCode = "ImagePullFailed"
	ReasonContainerStartPending        ReasonCode = "ContainerStartPending"
	ReasonContainerStartFailed         ReasonCode = "ContainerStartFailed"
	ReasonWorkloadEvicted              ReasonCode = "WorkloadEvicted"
	ReasonWorkloadPreempted            ReasonCode = "WorkloadPreempted"
	ReasonRunning                      ReasonCode = "Running"
	ReasonSucceeded                    ReasonCode = "Succeeded"
	ReasonFailed                       ReasonCode = "Failed"
	ReasonUnknown                      ReasonCode = "Unknown"
)

// ObjectReference identifies an object without any cluster endpoint.
type ObjectReference struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Namespace  string `json:"namespace,omitempty"`
	Name       string `json:"name"`
	UID        string `json:"uid,omitempty"`
}

// Condition is an allowlisted normalized condition.
type Condition struct {
	Type               string `json:"type"`
	Status             string `json:"status"`
	Reason             string `json:"reason,omitempty"`
	Message            string `json:"message,omitempty"`
	LastTransitionTime string `json:"lastTransitionTime,omitempty"`
	ObservedGeneration *int64 `json:"observedGeneration,omitempty"`
}

// OwnerReference records only identity fields needed to prove lineage.
type OwnerReference struct {
	APIVersion string `json:"apiVersion"`
	Kind       string `json:"kind"`
	Name       string `json:"name"`
	UID        string `json:"uid,omitempty"`
	Controller bool   `json:"controller"`
}

// KeyValue is a deterministically ordered string key/value pair.
type KeyValue struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

// NamedValue is a deterministically ordered name/value pair.
type NamedValue struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// EvidenceCategory describes where evidence came from.
type EvidenceCategory string

const (
	EvidenceCategoryCondition    EvidenceCategory = "condition"
	EvidenceCategoryStatus       EvidenceCategory = "status"
	EvidenceCategorySpec         EvidenceCategory = "spec"
	EvidenceCategoryEvent        EvidenceCategory = "event"
	EvidenceCategoryRelationship EvidenceCategory = "relationship"
	EvidenceCategoryObservation  EvidenceCategory = "observation"
)

// Evidence records the exact basis for one or more findings.
type Evidence struct {
	ID               string           `json:"id"`
	Source           ObjectReference  `json:"source"`
	Category         EvidenceCategory `json:"category"`
	Field            string           `json:"field"`
	Value            string           `json:"value"`
	Confidence       Confidence       `json:"confidence"`
	ObservedAt       string           `json:"observedAt,omitempty"`
	RawReason        string           `json:"rawReason,omitempty"`
	RawMessage       string           `json:"rawMessage,omitempty"`
	VersionSensitive bool             `json:"versionSensitive"`
}
