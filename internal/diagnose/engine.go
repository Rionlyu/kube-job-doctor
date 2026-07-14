// Package diagnose implements Job Doctor's pure deterministic rule engine.
package diagnose

import (
	"context"
	"errors"
	"fmt"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/evidence"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
)

// Options controls report metadata without changing rule behavior.
type Options struct {
	Source      v1alpha1.DiagnosisSource
	ToolVersion string
}

type engine struct {
	snapshot v1alpha1.WorkloadSnapshot
	report   v1alpha1.Diagnosis
	evidence evidence.Builder
	events   map[string]string

	quotaReserved      bool
	quotaEvidenceID    string
	admitted           bool
	admittedEvidenceID string
	jobUnsuspended     bool
	podsScheduled      bool
	running            bool
	podsReadyWaiting   bool
}

// Diagnose evaluates a verified sanitized snapshot without cluster I/O or
// mutation. It does not mutate the input.
func Diagnose(
	ctx context.Context,
	input v1alpha1.WorkloadSnapshot,
	opts Options,
) (v1alpha1.Diagnosis, error) {
	if err := ctx.Err(); err != nil {
		return v1alpha1.Diagnosis{}, err
	}
	if err := snapshotio.Verify(input); err != nil {
		return v1alpha1.Diagnosis{}, fmt.Errorf("verify diagnosis snapshot: %w", err)
	}
	canonical, err := snapshotio.Seal(input)
	if err != nil {
		return v1alpha1.Diagnosis{}, fmt.Errorf("normalize diagnosis snapshot: %w", err)
	}
	if opts.Source == "" {
		opts.Source = v1alpha1.DiagnosisSourceSnapshot
	}
	if opts.Source != v1alpha1.DiagnosisSourceLive && opts.Source != v1alpha1.DiagnosisSourceSnapshot {
		return v1alpha1.Diagnosis{}, fmt.Errorf("invalid diagnosis source %q", opts.Source)
	}
	if opts.ToolVersion == "" {
		opts.ToolVersion = canonical.ToolVersion
	}

	e := &engine{snapshot: canonical, events: make(map[string]string)}
	e.report = v1alpha1.Diagnosis{
		APIVersion:    v1alpha1.APIVersion,
		Kind:          v1alpha1.DiagnosisKind,
		SchemaVersion: v1alpha1.SchemaVersion,
		ToolVersion:   opts.ToolVersion,
		GeneratedAt:   canonical.CollectionTime,
		Source:        opts.Source,
		Subject:       canonical.Subject,
		RelatedObjects: v1alpha1.RelatedObjects{
			References: relatedReferences(canonical),
			PodCount:   len(canonical.Pods),
			EventCount: len(canonical.Events),
		},
		Outcome:           v1alpha1.OutcomeUnknown,
		CurrentStage:      v1alpha1.StageUnknown,
		Stages:            initialStages(),
		Findings:          []v1alpha1.Finding{},
		Evidence:          []v1alpha1.Evidence{},
		SuggestedCommands: []string{},
		Limitations: []string{
			"Job Doctor describes current and recently observed state; it does not predict future admission, autoscaling, preemption, or scheduling.",
			"Job Doctor v0.1 does not collect Nodes or claim current node feasibility or resource fragmentation.",
		},
		Compatibility: v1alpha1.Compatibility{
			KubernetesServerVersion: canonical.KubernetesServerVersion,
			KueueAPIVersion:         canonical.KueueAPIVersion,
			SnapshotVersion:         canonical.SchemaVersion,
		},
		SnapshotDigest: canonical.Digest,
	}
	if canonical.Resolution.QueueNameSource == v1alpha1.QueueNameSourceDefault {
		e.report.Limitations = append(
			e.report.Limitations,
			"LocalQueue/default was observed at collection time; its presence does not prove that admission defaulting applied when an unlabeled Job was created.",
		)
	}

	e.assessSubject()
	e.assessWorkload()
	e.assessQueues()
	e.assessQuota()
	e.assessAdmissionChecks()
	e.assessControllerHandoff()
	e.assessPodScheduling()
	e.assessContainerStartup()
	e.assessRunning()
	e.assessTerminal()
	e.preserveEvents()

	if err := ctx.Err(); err != nil {
		return v1alpha1.Diagnosis{}, err
	}
	if len(e.report.Findings) == 0 || !e.hasPrimaryCandidate() {
		e.addUnknownFinding()
	}
	primary, err := selectPrimary(e.report.Findings)
	if err != nil {
		return v1alpha1.Diagnosis{}, err
	}
	e.report.PrimaryFindingID = primary.ID
	e.report.Outcome = primary.OutcomeContribution
	e.report.CurrentStage = primary.Stage
	e.report.Evidence = e.evidence.Items()
	e.report.SuggestedCommands = collectCommands(e.report.Findings)
	if hasMessageDerived(e.report.Findings, e.report.Evidence) {
		e.report.Limitations = append(
			e.report.Limitations,
			"Kubernetes and Kueue message classifications are version-sensitive; the raw condition or Event evidence is preserved unless Event messages were redacted.",
		)
	}
	if canonical.Resolution.JobOwnerState == v1alpha1.ResolutionUnsupported {
		e.report.Limitations = append(
			e.report.Limitations,
			"The Workload controller owner is unsupported in v0.1, so Job and Pod stages were not collected.",
		)
	}
	if err := evidence.ValidateLinks(e.report); err != nil {
		return v1alpha1.Diagnosis{}, fmt.Errorf("validate diagnosis evidence: %w", err)
	}
	return e.report, nil
}

func initialStages() []v1alpha1.StageAssessment {
	stages := v1alpha1.LifecycleStages()
	out := make([]v1alpha1.StageAssessment, 0, len(stages))
	for _, stage := range stages {
		out = append(out, v1alpha1.StageAssessment{
			Stage: stage, State: v1alpha1.StageStateUnknown,
			Reason: v1alpha1.ReasonUnknown, EvidenceIDs: []string{},
		})
	}
	return out
}

func (e *engine) setStage(
	stage v1alpha1.LifecycleStage,
	state v1alpha1.StageState,
	reason v1alpha1.ReasonCode,
	summary string,
	evidenceIDs ...string,
) {
	for i := range e.report.Stages {
		if e.report.Stages[i].Stage == stage {
			e.report.Stages[i].State = state
			e.report.Stages[i].Reason = reason
			e.report.Stages[i].Summary = summary
			e.report.Stages[i].EvidenceIDs = append([]string{}, evidenceIDs...)
			return
		}
	}
}

func (e *engine) addFinding(
	reason v1alpha1.ReasonCode,
	stage v1alpha1.LifecycleStage,
	state v1alpha1.StageState,
	outcome v1alpha1.Outcome,
	severity v1alpha1.Severity,
	confidence v1alpha1.Confidence,
	summary, explanation string,
	evidenceIDs []string,
	commands []string,
	limitations []string,
) string {
	id := fmt.Sprintf("f%03d", len(e.report.Findings)+1)
	e.report.Findings = append(e.report.Findings, v1alpha1.Finding{
		ID:                  id,
		Reason:              reason,
		Stage:               stage,
		State:               state,
		OutcomeContribution: outcome,
		Severity:            severity,
		Confidence:          confidence,
		Summary:             summary,
		Explanation:         explanation,
		EvidenceIDs:         append([]string{}, evidenceIDs...),
		SuggestedCommands:   append([]string{}, commands...),
		Limitations:         append([]string{}, limitations...),
	})
	return id
}

func (e *engine) hasPrimaryCandidate() bool {
	for _, finding := range e.report.Findings {
		if finding.State == v1alpha1.StageStateBlocked ||
			finding.State == v1alpha1.StageStateWaiting ||
			finding.State == v1alpha1.StageStateActive ||
			finding.Reason == v1alpha1.ReasonSucceeded ||
			finding.Reason == v1alpha1.ReasonFailed ||
			finding.Reason == v1alpha1.ReasonUnknown {
			return true
		}
	}
	return false
}

func (e *engine) addUnknownFinding() {
	evidenceID := e.evidence.Add(v1alpha1.Evidence{
		Source:     e.snapshot.Subject,
		Category:   v1alpha1.EvidenceCategoryObservation,
		Field:      "diagnosis",
		Value:      "insufficient evidence",
		Confidence: v1alpha1.ConfidenceUnknown,
		ObservedAt: e.snapshot.CollectionTime,
	})
	e.addFinding(
		v1alpha1.ReasonUnknown,
		v1alpha1.StageUnknown,
		v1alpha1.StageStateUnknown,
		v1alpha1.OutcomeUnknown,
		v1alpha1.SeverityWarning,
		v1alpha1.ConfidenceUnknown,
		"Job Doctor could not determine the current blocker.",
		"The collected structured state is insufficient for a safe classification.",
		[]string{evidenceID},
		nil,
		[]string{"Unknown is returned instead of inferring unobserved scheduler or controller state."},
	)
}

func relatedReferences(snapshot v1alpha1.WorkloadSnapshot) []v1alpha1.ObjectReference {
	out := []v1alpha1.ObjectReference{}
	appendReference := func(reference v1alpha1.ObjectReference) {
		if reference.Name == "" || sameObject(reference, snapshot.Subject) {
			return
		}
		out = append(out, reference)
	}
	if snapshot.Job != nil {
		appendReference(snapshot.Job.Reference)
	}
	if snapshot.Workload != nil {
		appendReference(snapshot.Workload.Reference)
	}
	for _, reference := range snapshot.Resolution.WorkloadCandidates {
		appendReference(reference)
	}
	if snapshot.LocalQueue != nil {
		appendReference(snapshot.LocalQueue.Reference)
	}
	if snapshot.ClusterQueue != nil {
		appendReference(snapshot.ClusterQueue.Reference)
	}
	for _, flavor := range snapshot.ResourceFlavors {
		appendReference(flavor.Reference)
	}
	for _, check := range snapshot.AdmissionChecks {
		appendReference(check.Reference)
	}
	for _, pod := range snapshot.Pods {
		appendReference(pod.Reference)
	}
	for _, event := range snapshot.Events {
		appendReference(event.Reference)
	}
	return out
}

func collectCommands(findings []v1alpha1.Finding) []string {
	seen := make(map[string]struct{})
	out := []string{}
	for _, finding := range findings {
		for _, command := range finding.SuggestedCommands {
			if command == "" {
				continue
			}
			if _, ok := seen[command]; ok {
				continue
			}
			seen[command] = struct{}{}
			out = append(out, command)
		}
	}
	return out
}

func hasMessageDerived(findings []v1alpha1.Finding, items []v1alpha1.Evidence) bool {
	for _, finding := range findings {
		if finding.Confidence == v1alpha1.ConfidenceMessageDerived {
			return true
		}
	}
	for _, item := range items {
		if item.Confidence == v1alpha1.ConfidenceMessageDerived {
			return true
		}
	}
	return false
}

func sameObject(a, b v1alpha1.ObjectReference) bool {
	return a.APIVersion == b.APIVersion && a.Kind == b.Kind &&
		a.Namespace == b.Namespace && a.Name == b.Name && a.UID == b.UID
}

var errNoPrimary = errors.New("no primary diagnosis finding")
