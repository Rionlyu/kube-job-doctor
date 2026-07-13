package v1alpha1

// Finding is an evidence-linked diagnosis statement.
type Finding struct {
	ID                  string         `json:"id"`
	Reason              ReasonCode     `json:"reason"`
	Stage               LifecycleStage `json:"stage"`
	State               StageState     `json:"state"`
	OutcomeContribution Outcome        `json:"outcomeContribution"`
	Severity            Severity       `json:"severity"`
	Confidence          Confidence     `json:"confidence"`
	Summary             string         `json:"summary"`
	Explanation         string         `json:"explanation"`
	EvidenceIDs         []string       `json:"evidenceIds"`
	SuggestedCommands   []string       `json:"suggestedCommands"`
	Limitations         []string       `json:"limitations"`
}

// StageAssessment is the deterministic assessment of one lifecycle stage.
type StageAssessment struct {
	Stage       LifecycleStage `json:"stage"`
	State       StageState     `json:"state"`
	Reason      ReasonCode     `json:"reason"`
	Summary     string         `json:"summary,omitempty"`
	EvidenceIDs []string       `json:"evidenceIds"`
}

// RelatedObjects summarizes the allowlisted objects behind a diagnosis.
type RelatedObjects struct {
	References []ObjectReference `json:"references"`
	PodCount   int               `json:"podCount"`
	EventCount int               `json:"eventCount"`
}

// Compatibility captures version metadata without a cluster endpoint.
type Compatibility struct {
	KubernetesServerVersion string `json:"kubernetesServerVersion,omitempty"`
	KueueAPIVersion         string `json:"kueueApiVersion,omitempty"`
	SnapshotVersion         string `json:"snapshotVersion,omitempty"`
}

// Diagnosis is QueueFlight's stable machine-readable report.
type Diagnosis struct {
	APIVersion        string            `json:"apiVersion"`
	Kind              string            `json:"kind"`
	SchemaVersion     string            `json:"schemaVersion"`
	ToolVersion       string            `json:"toolVersion"`
	GeneratedAt       string            `json:"generatedAt"`
	Source            DiagnosisSource   `json:"source"`
	Subject           ObjectReference   `json:"subject"`
	RelatedObjects    RelatedObjects    `json:"relatedObjects"`
	Outcome           Outcome           `json:"outcome"`
	CurrentStage      LifecycleStage    `json:"currentStage"`
	PrimaryFindingID  string            `json:"primaryFindingId"`
	Stages            []StageAssessment `json:"stages"`
	Findings          []Finding         `json:"findings"`
	Evidence          []Evidence        `json:"evidence"`
	SuggestedCommands []string          `json:"suggestedCommands"`
	Limitations       []string          `json:"limitations"`
	Compatibility     Compatibility     `json:"compatibility"`
	SnapshotDigest    string            `json:"snapshotDigest,omitempty"`
}
