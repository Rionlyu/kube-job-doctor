package v1alpha1

// ResolutionState preserves whether a related object was absent, ambiguous, or
// deliberately not collected. This is required for faithful offline diagnosis.
type ResolutionState string

const (
	ResolutionFound        ResolutionState = "found"
	ResolutionAbsent       ResolutionState = "absent"
	ResolutionAmbiguous    ResolutionState = "ambiguous"
	ResolutionUnsupported  ResolutionState = "unsupported"
	ResolutionNotCollected ResolutionState = "not-collected"
)

// QueueNameSource identifies how a LocalQueue name was resolved.
type QueueNameSource string

const (
	QueueNameSourceWorkload QueueNameSource = "workload"
	QueueNameSourceJobLabel QueueNameSource = "job-label"
	QueueNameSourceDefault  QueueNameSource = "default"
	QueueNameSourceNone     QueueNameSource = "none"
)

// CollectionResolution preserves significant collection and lineage results.
type CollectionResolution struct {
	JobOwnerState        ResolutionState   `json:"jobOwnerState"`
	WorkloadState        ResolutionState   `json:"workloadState"`
	WorkloadCandidates   []ObjectReference `json:"workloadCandidates"`
	QueueName            string            `json:"queueName,omitempty"`
	QueueNameSource      QueueNameSource   `json:"queueNameSource"`
	LocalQueueState      ResolutionState   `json:"localQueueState"`
	ClusterQueueState    ResolutionState   `json:"clusterQueueState"`
	ResourceFlavorsState ResolutionState   `json:"resourceFlavorsState"`
	AdmissionChecksState ResolutionState   `json:"admissionChecksState"`
	PodsState            ResolutionState   `json:"podsState"`
	EventsState          ResolutionState   `json:"eventsState"`
}

// Taint is an allowlisted normalized taint.
type Taint struct {
	Key    string `json:"key"`
	Value  string `json:"value,omitempty"`
	Effect string `json:"effect"`
}

// Toleration is an allowlisted normalized toleration.
type Toleration struct {
	Key               string `json:"key,omitempty"`
	Operator          string `json:"operator,omitempty"`
	Value             string `json:"value,omitempty"`
	Effect            string `json:"effect,omitempty"`
	TolerationSeconds *int64 `json:"tolerationSeconds,omitempty"`
}

// AffinitySummary records structure, not raw selectors.
type AffinitySummary struct {
	NodeAffinityPresent    bool `json:"nodeAffinityPresent"`
	PodAffinityPresent     bool `json:"podAffinityPresent"`
	PodAntiAffinityPresent bool `json:"podAntiAffinityPresent"`
	RequiredTermCount      int  `json:"requiredTermCount"`
	PreferredTermCount     int  `json:"preferredTermCount"`
}

// TopologySpreadConstraint is a sanitized scheduling constraint.
type TopologySpreadConstraint struct {
	MaxSkew           int32  `json:"maxSkew"`
	TopologyKey       string `json:"topologyKey"`
	WhenUnsatisfiable string `json:"whenUnsatisfiable"`
	MinDomains        *int32 `json:"minDomains,omitempty"`
	SelectorPresent   bool   `json:"selectorPresent"`
}

// ContainerResources is a sanitized per-container scheduling summary.
type ContainerResources struct {
	Name        string       `json:"name"`
	ImageDigest string       `json:"imageDigest,omitempty"`
	Requests    []NamedValue `json:"requests"`
	Limits      []NamedValue `json:"limits"`
}

// SchedulingSpec contains only allowlisted scheduling-relevant Pod fields.
type SchedulingSpec struct {
	SchedulerName     string                     `json:"schedulerName,omitempty"`
	PriorityClassName string                     `json:"priorityClassName,omitempty"`
	RuntimeClassName  string                     `json:"runtimeClassName,omitempty"`
	NodeSelector      []KeyValue                 `json:"nodeSelector"`
	Tolerations       []Toleration               `json:"tolerations"`
	Affinity          AffinitySummary            `json:"affinity"`
	TopologySpread    []TopologySpreadConstraint `json:"topologySpread"`
	Containers        []ContainerResources       `json:"containers"`
}

// JobStatusCounts is the allowlisted Job status counter set.
type JobStatusCounts struct {
	Active      int32  `json:"active"`
	Ready       *int32 `json:"ready,omitempty"`
	Succeeded   int32  `json:"succeeded"`
	Failed      int32  `json:"failed"`
	Terminating *int32 `json:"terminating,omitempty"`
}

// Job is the sanitized Job representation.
type Job struct {
	Reference             ObjectReference `json:"reference"`
	CreationTime          string          `json:"creationTime,omitempty"`
	Generation            int64           `json:"generation"`
	QueueNameLabel        string          `json:"queueNameLabel,omitempty"`
	ManagedBy             *string         `json:"managedBy,omitempty"`
	Suspend               *bool           `json:"suspend,omitempty"`
	Completions           *int32          `json:"completions,omitempty"`
	Parallelism           *int32          `json:"parallelism,omitempty"`
	ActiveDeadlineSeconds *int64          `json:"activeDeadlineSeconds,omitempty"`
	Conditions            []Condition     `json:"conditions"`
	Status                JobStatusCounts `json:"status"`
	PodTemplate           SchedulingSpec  `json:"podTemplate"`
}

// PodSetSummary records the Workload PodSet identity and desired count.
type PodSetSummary struct {
	Name       string         `json:"name"`
	Count      int32          `json:"count"`
	Scheduling SchedulingSpec `json:"scheduling"`
}

// FlavorAssignment records a resource-to-flavor assignment.
type FlavorAssignment struct {
	Resource string `json:"resource"`
	Flavor   string `json:"flavor"`
}

// PodSetAssignment records the sanitized quota assignment for a PodSet.
type PodSetAssignment struct {
	Name          string             `json:"name"`
	Count         *int32             `json:"count,omitempty"`
	Flavors       []FlavorAssignment `json:"flavors"`
	ResourceUsage []NamedValue       `json:"resourceUsage"`
	Topology      string             `json:"topology,omitempty"`
}

// WorkloadAdmissionCheck records one Workload check state.
type WorkloadAdmissionCheck struct {
	Name               string   `json:"name"`
	State              string   `json:"state"`
	Message            string   `json:"message,omitempty"`
	LastTransitionTime string   `json:"lastTransitionTime,omitempty"`
	PodSetNames        []string `json:"podSetNames"`
}

// Workload is the sanitized Kueue Workload representation.
type Workload struct {
	Reference       ObjectReference          `json:"reference"`
	CreationTime    string                   `json:"creationTime,omitempty"`
	Generation      int64                    `json:"generation"`
	QueueName       string                   `json:"queueName,omitempty"`
	Active          *bool                    `json:"active,omitempty"`
	Owners          []OwnerReference         `json:"owners"`
	PodSets         []PodSetSummary          `json:"podSets"`
	Conditions      []Condition              `json:"conditions"`
	ClusterQueue    string                   `json:"clusterQueue,omitempty"`
	Assignments     []PodSetAssignment       `json:"assignments"`
	AdmissionChecks []WorkloadAdmissionCheck `json:"admissionChecks"`
}

// ResourceQuota records one named quota value.
type ResourceQuota struct {
	Resource       string `json:"resource"`
	NominalQuota   string `json:"nominalQuota,omitempty"`
	BorrowingLimit string `json:"borrowingLimit,omitempty"`
	LendingLimit   string `json:"lendingLimit,omitempty"`
}

// FlavorQuota records quota configured for one ResourceFlavor.
type FlavorQuota struct {
	Flavor    string          `json:"flavor"`
	Resources []ResourceQuota `json:"resources"`
}

// LocalQueue is the sanitized Kueue LocalQueue representation.
type LocalQueue struct {
	Reference    ObjectReference `json:"reference"`
	Generation   int64           `json:"generation"`
	ClusterQueue string          `json:"clusterQueue"`
	StopPolicy   string          `json:"stopPolicy,omitempty"`
	Conditions   []Condition     `json:"conditions"`
	Reservations []NamedValue    `json:"reservations"`
}

// ClusterQueue is the sanitized Kueue ClusterQueue representation.
type ClusterQueue struct {
	Reference       ObjectReference `json:"reference"`
	Generation      int64           `json:"generation"`
	Cohort          string          `json:"cohort,omitempty"`
	StopPolicy      string          `json:"stopPolicy,omitempty"`
	Conditions      []Condition     `json:"conditions"`
	AdmissionChecks []string        `json:"admissionChecks"`
	Quotas          []FlavorQuota   `json:"quotas"`
}

// ResourceFlavor is the sanitized configuration evidence for one flavor.
type ResourceFlavor struct {
	Reference    ObjectReference `json:"reference"`
	NodeLabels   []KeyValue      `json:"nodeLabels"`
	NodeTaints   []Taint         `json:"nodeTaints"`
	Tolerations  []Toleration    `json:"tolerations"`
	TopologyName string          `json:"topologyName,omitempty"`
}

// AdmissionCheck is the sanitized Kueue AdmissionCheck representation.
type AdmissionCheck struct {
	Reference      ObjectReference `json:"reference"`
	ControllerName string          `json:"controllerName"`
	Conditions     []Condition     `json:"conditions"`
}

// ContainerStatus is an allowlisted current container state.
type ContainerStatus struct {
	Name               string `json:"name"`
	Ready              bool   `json:"ready"`
	RestartCount       int32  `json:"restartCount"`
	WaitingReason      string `json:"waitingReason,omitempty"`
	WaitingMessage     string `json:"waitingMessage,omitempty"`
	TerminatedReason   string `json:"terminatedReason,omitempty"`
	TerminatedExitCode *int32 `json:"terminatedExitCode,omitempty"`
}

// Pod is the sanitized Kubernetes Pod representation.
type Pod struct {
	Reference         ObjectReference   `json:"reference"`
	CreationTime      string            `json:"creationTime,omitempty"`
	Owners            []OwnerReference  `json:"owners"`
	Phase             string            `json:"phase"`
	HasNominatedNode  bool              `json:"hasNominatedNode"`
	PodScheduled      *Condition        `json:"podScheduled,omitempty"`
	ContainerStatuses []ContainerStatus `json:"containerStatuses"`
	Scheduling        SchedulingSpec    `json:"scheduling"`
}

// Event is a UID-verified sanitized core/v1 Event.
type Event struct {
	Reference           ObjectReference `json:"reference"`
	InvolvedObject      ObjectReference `json:"involvedObject"`
	Type                string          `json:"type,omitempty"`
	Reason              string          `json:"reason,omitempty"`
	Message             string          `json:"message,omitempty"`
	MessageRedacted     bool            `json:"messageRedacted"`
	Count               int32           `json:"count"`
	ObservedTime        string          `json:"observedTime,omitempty"`
	ReportingController string          `json:"reportingController,omitempty"`
}

// WorkloadSnapshot is a strict, sanitized, portable diagnosis input.
type WorkloadSnapshot struct {
	APIVersion              string               `json:"apiVersion"`
	Kind                    string               `json:"kind"`
	SchemaVersion           string               `json:"schemaVersion"`
	ToolVersion             string               `json:"toolVersion"`
	CollectionTime          string               `json:"collectionTime"`
	SourceContext           string               `json:"sourceContext,omitempty"`
	Subject                 ObjectReference      `json:"subject"`
	KubernetesServerVersion string               `json:"kubernetesServerVersion,omitempty"`
	KueueAPIVersion         string               `json:"kueueApiVersion"`
	DigestAlgorithm         string               `json:"digestAlgorithm"`
	Digest                  string               `json:"digest"`
	Resolution              CollectionResolution `json:"resolution"`
	Job                     *Job                 `json:"job,omitempty"`
	Workload                *Workload            `json:"workload,omitempty"`
	LocalQueue              *LocalQueue          `json:"localQueue,omitempty"`
	ClusterQueue            *ClusterQueue        `json:"clusterQueue,omitempty"`
	ResourceFlavors         []ResourceFlavor     `json:"resourceFlavors"`
	AdmissionChecks         []AdmissionCheck     `json:"admissionChecks"`
	Pods                    []Pod                `json:"pods"`
	Events                  []Event              `json:"events"`
}
