package diagnose

import (
	"fmt"

	v1alpha1 "github.com/Rionlyu/queueflight/api/v1alpha1"
	"github.com/Rionlyu/queueflight/internal/messageparse"
)

const builtInJobController = "kubernetes.io/job-controller"

func usesUnsupportedJobController(job *v1alpha1.Job) bool {
	return job != nil && job.ManagedBy != nil && *job.ManagedBy != builtInJobController
}

func (e *engine) assessSubject() {
	id := e.observation(
		e.snapshot.Subject,
		v1alpha1.EvidenceCategoryObservation,
		"object",
		"present",
		v1alpha1.ConfidenceObserved,
	)
	e.setStage(
		v1alpha1.StageSubject,
		v1alpha1.StageStateComplete,
		v1alpha1.ReasonSubjectFound,
		"The requested subject was collected.",
		id,
	)
	e.addFinding(
		v1alpha1.ReasonSubjectFound,
		v1alpha1.StageSubject,
		v1alpha1.StageStateComplete,
		v1alpha1.OutcomeUnknown,
		v1alpha1.SeverityInfo,
		v1alpha1.ConfidenceObserved,
		"The requested subject exists.",
		"QueueFlight collected the requested object by exact namespace and name.",
		[]string{id},
		objectCommands(e.snapshot.Subject),
		nil,
	)
}

func (e *engine) assessWorkload() {
	switch e.snapshot.Resolution.WorkloadState {
	case v1alpha1.ResolutionFound:
		if e.snapshot.Workload == nil {
			e.setStage(v1alpha1.StageWorkloadCreation, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "Workload resolution is inconsistent.")
			return
		}
		id := e.observation(
			e.snapshot.Workload.Reference,
			v1alpha1.EvidenceCategoryRelationship,
			"lineage",
			"verified",
			v1alpha1.ConfidenceObserved,
		)
		e.setStage(
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateComplete,
			v1alpha1.ReasonWorkloadFound,
			"A UID-verified Workload was found.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonWorkloadFound,
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateComplete,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityInfo,
			v1alpha1.ConfidenceObserved,
			"The Kueue Workload was found.",
			"QueueFlight verified the supported subject or controller-owner relationship.",
			[]string{id},
			objectCommands(e.snapshot.Workload.Reference),
			nil,
		)
	case v1alpha1.ResolutionAbsent:
		id := e.observation(
			e.snapshot.Subject,
			v1alpha1.EvidenceCategoryRelationship,
			"related.workload",
			"not found",
			v1alpha1.ConfidenceInferred,
		)
		e.setStage(
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateWaiting,
			v1alpha1.ReasonWorkloadNotCreated,
			"No UID-verified Workload was found.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonWorkloadNotCreated,
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateWaiting,
			v1alpha1.OutcomeWaiting,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceInferred,
			"The Job does not have a verified Kueue Workload yet.",
			"Neither the Job UID label query nor the controller-owner fallback found a matching Workload.",
			[]string{id},
			objectCommands(e.snapshot.Subject),
			[]string{"Object absence is an observation at collection time, not a prediction about future controller activity."},
		)
	case v1alpha1.ResolutionAmbiguous:
		ids := []string{}
		commands := []string{}
		for _, candidate := range e.snapshot.Resolution.WorkloadCandidates {
			ids = append(ids, e.observation(
				candidate,
				v1alpha1.EvidenceCategoryRelationship,
				"controllerOwner",
				"matches requested Job",
				v1alpha1.ConfidenceObserved,
			))
			commands = append(commands, objectCommands(candidate)...)
		}
		e.setStage(
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateBlocked,
			v1alpha1.ReasonMultipleWorkloadsFound,
			"Multiple Workloads have a verified relationship to the Job.",
			ids...,
		)
		e.addFinding(
			v1alpha1.ReasonMultipleWorkloadsFound,
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceObserved,
			"Multiple Workloads match the Job.",
			"QueueFlight will not choose one matching Workload arbitrarily.",
			ids,
			commands,
			nil,
		)
	default:
		e.setStage(
			v1alpha1.StageWorkloadCreation,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"Workload collection did not produce a supported resolution.",
		)
	}
}

func (e *engine) assessQueues() {
	if e.snapshot.Resolution.QueueNameSource == v1alpha1.QueueNameSourceNone ||
		e.snapshot.Resolution.QueueName == "" {
		id := e.observation(
			e.snapshot.Subject,
			v1alpha1.EvidenceCategorySpec,
			"queueName",
			"absent",
			v1alpha1.ConfidenceObserved,
		)
		e.setStage(
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.ReasonQueueNameMissing,
			"No queue name or observed default LocalQueue is available.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonQueueNameMissing,
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceObserved,
			"The queue name cannot be resolved.",
			"The Workload or Job does not identify a LocalQueue, and LocalQueue/default was not observed.",
			[]string{id},
			objectCommands(e.snapshot.Subject),
			nil,
		)
		return
	}
	if e.snapshot.Resolution.LocalQueueState == v1alpha1.ResolutionAbsent {
		id := e.observation(
			e.snapshot.Subject,
			v1alpha1.EvidenceCategoryRelationship,
			"LocalQueue/"+e.snapshot.Resolution.QueueName,
			"not found",
			v1alpha1.ConfidenceObserved,
		)
		e.setStage(
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.ReasonLocalQueueNotFound,
			"The referenced LocalQueue was not found.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonLocalQueueNotFound,
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceObserved,
			"The referenced LocalQueue does not exist.",
			"QueueFlight performed an exact namespaced LocalQueue read.",
			[]string{id},
			objectCommands(e.snapshot.Subject),
			nil,
		)
		return
	}
	if e.snapshot.Resolution.LocalQueueState != v1alpha1.ResolutionFound || e.snapshot.LocalQueue == nil {
		value := string(e.snapshot.Resolution.LocalQueueState)
		if e.snapshot.Resolution.LocalQueueState == v1alpha1.ResolutionFound {
			value += " (object missing)"
		}
		id := e.observation(
			e.snapshot.Subject,
			v1alpha1.EvidenceCategoryRelationship,
			"resolution.localQueueState",
			value,
			v1alpha1.ConfidenceUnknown,
		)
		e.setStage(
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"The LocalQueue was not conclusively collected.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The LocalQueue state is unknown.",
			"The snapshot does not prove that the referenced LocalQueue was found or absent.",
			[]string{id},
			objectCommands(e.snapshot.Subject),
			nil,
		)
		return
	}

	local := e.snapshot.LocalQueue
	localEvidence, localActive := e.queueActiveEvidence(
		local.Reference,
		local.Generation,
		local.Conditions,
		"Active",
		local.StopPolicy,
	)
	if !localActive {
		state, reason, confidence := queueState(localEvidence)
		e.setStage(v1alpha1.StageQueueResolution, state, reason, "The LocalQueue is inactive or its state is unknown.", localEvidence.id)
		e.addFinding(
			reason,
			v1alpha1.StageQueueResolution,
			state,
			outcomeForState(state),
			severityForState(state),
			confidence,
			localEvidence.summary,
			localEvidence.explanation,
			[]string{localEvidence.id},
			objectCommands(local.Reference),
			nil,
		)
		return
	}

	if e.snapshot.Resolution.ClusterQueueState == v1alpha1.ResolutionAbsent {
		id := e.observation(
			local.Reference,
			v1alpha1.EvidenceCategoryRelationship,
			"spec.clusterQueue",
			local.ClusterQueue+" (not found)",
			v1alpha1.ConfidenceObserved,
		)
		e.setStage(
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.ReasonClusterQueueNotFound,
			"The backing ClusterQueue was not found.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonClusterQueueNotFound,
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceObserved,
			"The backing ClusterQueue does not exist.",
			"The LocalQueue references a ClusterQueue that was not observed.",
			[]string{id},
			objectCommands(local.Reference),
			nil,
		)
		return
	}
	if e.snapshot.Resolution.ClusterQueueState != v1alpha1.ResolutionFound || e.snapshot.ClusterQueue == nil {
		value := string(e.snapshot.Resolution.ClusterQueueState)
		if e.snapshot.Resolution.ClusterQueueState == v1alpha1.ResolutionFound {
			value += " (object missing)"
		}
		id := e.observation(
			local.Reference,
			v1alpha1.EvidenceCategoryRelationship,
			"resolution.clusterQueueState",
			value,
			v1alpha1.ConfidenceUnknown,
		)
		e.setStage(
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"The ClusterQueue was not conclusively collected.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageQueueResolution,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The ClusterQueue state is unknown.",
			"The snapshot does not prove that the referenced ClusterQueue was found or absent.",
			[]string{id},
			objectCommands(local.Reference),
			nil,
		)
		return
	}
	cluster := e.snapshot.ClusterQueue
	clusterEvidence, clusterActive := e.queueActiveEvidence(
		cluster.Reference,
		cluster.Generation,
		cluster.Conditions,
		"Active",
		cluster.StopPolicy,
	)
	if !clusterActive {
		state, reason, confidence := queueState(clusterEvidence)
		if reason == v1alpha1.ReasonLocalQueueInactive {
			reason = v1alpha1.ReasonClusterQueueInactive
		}
		e.setStage(v1alpha1.StageQueueResolution, state, reason, "The ClusterQueue is inactive or its state is unknown.", clusterEvidence.id)
		e.addFinding(
			reason,
			v1alpha1.StageQueueResolution,
			state,
			outcomeForState(state),
			severityForState(state),
			confidence,
			replaceQueueName(clusterEvidence.summary, "ClusterQueue"),
			clusterEvidence.explanation,
			[]string{clusterEvidence.id},
			objectCommands(cluster.Reference),
			nil,
		)
		return
	}

	ids := []string{localEvidence.id, clusterEvidence.id}
	e.setStage(
		v1alpha1.StageQueueResolution,
		v1alpha1.StageStateComplete,
		v1alpha1.ReasonQueueResolved,
		"The LocalQueue and ClusterQueue are active.",
		ids...,
	)
	e.addFinding(
		v1alpha1.ReasonQueueResolved,
		v1alpha1.StageQueueResolution,
		v1alpha1.StageStateComplete,
		v1alpha1.OutcomeUnknown,
		v1alpha1.SeverityInfo,
		v1alpha1.ConfidenceStructured,
		"The queue path is active.",
		"Both queue Active conditions are True.",
		ids,
		[]string{},
		nil,
	)
}

type queueEvidence struct {
	id          string
	active      bool
	known       bool
	summary     string
	explanation string
}

func (e *engine) queueActiveEvidence(
	reference v1alpha1.ObjectReference,
	generation int64,
	conditions []v1alpha1.Condition,
	conditionType, stopPolicy string,
) (queueEvidence, bool) {
	if stopPolicy != "" && stopPolicy != "None" {
		id := e.observation(
			reference,
			v1alpha1.EvidenceCategorySpec,
			"spec.stopPolicy",
			stopPolicy,
			v1alpha1.ConfidenceStructured,
		)
		return queueEvidence{
			id: id, known: true,
			summary:     "The LocalQueue is stopped.",
			explanation: "The configured stop policy makes the queue inactive.",
		}, false
	}
	condition, ok := findCondition(conditions, conditionType)
	if !ok {
		id := e.observation(
			reference,
			v1alpha1.EvidenceCategoryCondition,
			"status.conditions[type=Active]",
			"absent",
			v1alpha1.ConfidenceUnknown,
		)
		return queueEvidence{
			id: id, known: false,
			summary:     "The LocalQueue activity is unknown.",
			explanation: "No Active condition was collected; QueueFlight does not assume the queue is active.",
		}, false
	}
	if !conditionCurrentForGeneration(condition, generation) {
		observedGeneration := "absent"
		if condition.ObservedGeneration != nil {
			observedGeneration = fmt.Sprintf("%d", *condition.ObservedGeneration)
		}
		id := e.evidence.Add(v1alpha1.Evidence{
			Source:     reference,
			Category:   v1alpha1.EvidenceCategoryCondition,
			Field:      "status.conditions[type=Active].observedGeneration/metadata.generation",
			Value:      observedGeneration + "/" + fmt.Sprintf("%d", generation),
			Confidence: v1alpha1.ConfidenceStructured,
			ObservedAt: condition.LastTransitionTime,
			RawReason:  condition.Reason,
			RawMessage: condition.Message,
		})
		e.addLimitation(
			"One or more Kueue queue Active conditions were observed for a different object generation and were not treated as current state.",
		)
		return queueEvidence{
			id: id, known: false,
			summary:     "The LocalQueue activity is unknown.",
			explanation: "The Active condition belongs to a different queue generation and was not treated as current.",
		}, false
	}
	id := e.conditionEvidence(reference, condition)
	if conditionTrue(condition) {
		return queueEvidence{id: id, active: true, known: true}, true
	}
	if conditionFalse(condition) {
		return queueEvidence{
			id: id, known: true,
			summary:     "The LocalQueue is inactive.",
			explanation: conditionExplanation("The Active condition is False.", condition),
		}, false
	}
	return queueEvidence{
		id: id, known: false,
		summary:     "The LocalQueue activity is unknown.",
		explanation: "The Active condition is neither True nor False.",
	}, false
}

func queueState(item queueEvidence) (v1alpha1.StageState, v1alpha1.ReasonCode, v1alpha1.Confidence) {
	if item.known {
		return v1alpha1.StageStateBlocked, v1alpha1.ReasonLocalQueueInactive, v1alpha1.ConfidenceStructured
	}
	return v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, v1alpha1.ConfidenceUnknown
}

func replaceQueueName(value, replacement string) string {
	if value == "" {
		return "The " + replacement + " activity is unknown."
	}
	for _, old := range []string{"LocalQueue"} {
		if index := indexOf(value, old); index >= 0 {
			return value[:index] + replacement + value[index+len(old):]
		}
	}
	return value
}

func indexOf(value, substring string) int {
	for i := 0; i+len(substring) <= len(value); i++ {
		if value[i:i+len(substring)] == substring {
			return i
		}
	}
	return -1
}

func (e *engine) assessQuota() {
	if e.snapshot.Workload == nil {
		e.setStage(
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateNotStarted,
			v1alpha1.ReasonUnknown,
			"Quota cannot be assessed without one resolved Workload.",
		)
		return
	}
	workload := e.snapshot.Workload

	type quotaTransition struct {
		reason      v1alpha1.ReasonCode
		condition   v1alpha1.Condition
		evidenceID  string
		summary     string
		explanation string
	}
	transitions := []quotaTransition{}
	for _, candidate := range []struct {
		conditionType string
		reason        v1alpha1.ReasonCode
		summary       string
		explanation   string
	}{
		{"Preempted", v1alpha1.ReasonWorkloadPreempted, "The Workload was preempted.", "The Workload Preempted condition is True."},
		{"Evicted", v1alpha1.ReasonWorkloadEvicted, "The Workload was evicted.", "The Workload Evicted condition is True."},
	} {
		condition, ok := findCondition(workload.Conditions, candidate.conditionType)
		if !ok || !conditionTrue(condition) {
			continue
		}
		if !conditionCurrentForGeneration(condition, workload.Generation) {
			e.staleWorkloadConditionEvidence(condition)
			continue
		}
		id := e.conditionEvidence(workload.Reference, condition)
		transitions = append(transitions, quotaTransition{
			reason: candidate.reason, condition: condition, evidenceID: id,
			summary:     candidate.summary,
			explanation: conditionExplanation(candidate.explanation, condition),
		})
		e.addFinding(
			candidate.reason,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceStructured,
			candidate.summary,
			conditionExplanation(candidate.explanation, condition),
			[]string{id},
			objectCommands(workload.Reference),
			nil,
		)
	}
	if len(transitions) != 0 {
		selected := transitions[0]
		for _, candidate := range transitions[1:] {
			if reasonRank(candidate.reason) < reasonRank(selected.reason) {
				selected = candidate
			}
		}
		e.setStage(
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateBlocked,
			selected.reason,
			selected.summary,
			selected.evidenceID,
		)
		return
	}
	if workload.Active != nil && !*workload.Active {
		id := e.observation(
			workload.Reference,
			v1alpha1.EvidenceCategorySpec,
			"spec.active",
			"false",
			v1alpha1.ConfidenceStructured,
		)
		e.setStage(
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateBlocked,
			v1alpha1.ReasonWorkloadSuspended,
			"The Workload is inactive.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonWorkloadSuspended,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceStructured,
			"The Workload is inactive.",
			"spec.active is False, so Kueue will not admit the Workload.",
			[]string{id},
			objectCommands(workload.Reference),
			nil,
		)
		return
	}

	condition, ok := findCondition(workload.Conditions, "QuotaReserved")
	if !ok {
		if workload.ClusterQueue != "" {
			id := e.observation(
				workload.Reference,
				v1alpha1.EvidenceCategoryStatus,
				"status.admission.clusterQueue",
				workload.ClusterQueue,
				v1alpha1.ConfidenceStructured,
			)
			e.quotaReserved = true
			e.quotaEvidenceID = id
			e.setStage(v1alpha1.StageQuotaReservation, v1alpha1.StageStateComplete, v1alpha1.ReasonQuotaReserved, "The Workload has an admission reservation.", id)
			return
		}
		id := e.observation(
			workload.Reference,
			v1alpha1.EvidenceCategoryCondition,
			"status.conditions[type=QuotaReserved]",
			"absent",
			v1alpha1.ConfidenceUnknown,
		)
		e.setStage(v1alpha1.StageQuotaReservation, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "Quota reservation state is unknown.", id)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"Quota reservation state is unknown.",
			"No QuotaReserved condition or admission assignment was collected.",
			[]string{id},
			objectCommands(workload.Reference),
			nil,
		)
		return
	}
	if !conditionCurrentForGeneration(condition, workload.Generation) {
		id := e.staleWorkloadConditionEvidence(condition)
		e.setStage(
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"The QuotaReserved condition belongs to a different Workload generation.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The current quota reservation state is unknown.",
			"The collected QuotaReserved condition does not match the Workload generation.",
			[]string{id},
			objectCommands(workload.Reference),
			nil,
		)
		return
	}
	id := e.conditionEvidence(workload.Reference, condition)
	if conditionTrue(condition) {
		e.quotaReserved = true
		e.quotaEvidenceID = id
		e.setStage(v1alpha1.StageQuotaReservation, v1alpha1.StageStateComplete, v1alpha1.ReasonQuotaReserved, "Quota is reserved.", id)
		e.addFinding(
			v1alpha1.ReasonQuotaReserved,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateComplete,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityInfo,
			v1alpha1.ConfidenceStructured,
			"The Workload has reserved quota.",
			"The QuotaReserved condition is True.",
			[]string{id},
			nil,
			nil,
		)
		return
	}
	if !conditionFalse(condition) {
		e.setStage(v1alpha1.StageQuotaReservation, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "Quota reservation state is unknown.", id)
		return
	}
	if admitted, admittedPresent := findCondition(workload.Conditions, "Admitted"); admittedPresent && conditionTrue(admitted) && conditionCurrentForGeneration(admitted, workload.Generation) {
		admittedID := e.conditionEvidence(workload.Reference, admitted)
		ids := []string{id, admittedID}
		e.setStage(
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"QuotaReserved=False contradicts Admitted=True.",
			ids...,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageQuotaReservation,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The Workload quota and admission conditions conflict.",
			"QueueFlight will not choose between current QuotaReserved=False and Admitted=True conditions.",
			ids,
			objectCommands(workload.Reference),
			nil,
		)
		e.addLimitation("Conflicting current conditions are preserved and reported as Unknown instead of choosing one arbitrarily.")
		return
	}

	reason, state, outcome, summary := mapQuotaReason(condition.Reason)
	confidence := v1alpha1.ConfidenceStructured
	evidenceIDs := []string{id}
	if condition.Reason == "Pending" {
		parsed := messageparse.ParseKueueQuota(condition.Message)
		if parsed.Matched {
			reason, state, outcome, summary = mapParsedQuotaReason(parsed.Reason)
			confidence = v1alpha1.ConfidenceMessageDerived
			evidenceIDs = append(evidenceIDs, e.conditionMessageEvidence(workload.Reference, condition))
		}
	}
	if reason == v1alpha1.ReasonUnknown {
		confidence = v1alpha1.ConfidenceUnknown
	}
	e.setStage(v1alpha1.StageQuotaReservation, state, reason, summary, evidenceIDs...)
	e.addFinding(
		reason,
		v1alpha1.StageQuotaReservation,
		state,
		outcome,
		severityForState(state),
		confidence,
		summary,
		conditionExplanation("The QuotaReserved condition is False.", condition),
		evidenceIDs,
		objectCommands(workload.Reference),
		quotaLimitations(reason),
	)
}

func mapQuotaReason(raw string) (v1alpha1.ReasonCode, v1alpha1.StageState, v1alpha1.Outcome, string) {
	switch raw {
	case "WaitingForQuota":
		return v1alpha1.ReasonWaitingForQuota, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "The Workload is waiting for quota."
	case "ExceedsMaxQuota":
		return v1alpha1.ReasonExceedsMaxQuota, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "The Workload exceeds the maximum available quota."
	case "NoMatchingFlavor":
		return v1alpha1.ReasonNoMatchingFlavor, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue did not find a matching ResourceFlavor."
	case "TopologyPlacementFailed":
		return v1alpha1.ReasonTopologyPlacementFailed, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue could not place the Workload for its topology request."
	case "WaitingForPreemptedWorkloads":
		return v1alpha1.ReasonWaitingForPreemptedWorkloads, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "The Workload is waiting for preempted workloads to release quota."
	case "PendingEvaluation":
		return v1alpha1.ReasonPendingEvaluation, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "The Workload is pending Kueue evaluation."
	case "WaitingForPodsReady":
		return v1alpha1.ReasonWaitingForPodsReady, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "Kueue is waiting for Pods to become ready."
	case "Misconfigured":
		return v1alpha1.ReasonQuotaMisconfigured, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue reports a quota configuration problem."
	case "Suspended":
		return v1alpha1.ReasonWorkloadSuspended, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue reports that the Workload is suspended."
	default:
		return v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown, v1alpha1.OutcomeUnknown, "Kueue returned an unrecognized quota reason."
	}
}

func mapParsedQuotaReason(reason v1alpha1.ReasonCode) (v1alpha1.ReasonCode, v1alpha1.StageState, v1alpha1.Outcome, string) {
	switch reason {
	case v1alpha1.ReasonWaitingForQuota:
		return reason, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "The Workload is waiting for available quota."
	case v1alpha1.ReasonExceedsMaxQuota:
		return reason, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "The Workload request exceeds the maximum configured quota."
	case v1alpha1.ReasonNoMatchingFlavor:
		return reason, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue did not find an available referenced ResourceFlavor."
	case v1alpha1.ReasonTopologyPlacementFailed:
		return reason, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked, "Kueue could not satisfy the Workload topology request."
	case v1alpha1.ReasonWaitingForPreemptedWorkloads:
		return reason, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting, "The Workload is waiting for preempted workloads to release quota."
	default:
		return v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown, v1alpha1.OutcomeUnknown, "Kueue returned an unrecognized quota message."
	}
}

func quotaLimitations(reason v1alpha1.ReasonCode) []string {
	switch reason {
	case v1alpha1.ReasonWaitingForQuota, v1alpha1.ReasonWaitingForPreemptedWorkloads:
		return []string{"QueueFlight does not infer queue position, admission time, future preemption, or autoscaler behavior."}
	case v1alpha1.ReasonNoMatchingFlavor, v1alpha1.ReasonTopologyPlacementFailed:
		return []string{"ResourceFlavor and topology fields are configuration evidence; QueueFlight does not inspect Nodes or simulate feasibility."}
	default:
		return nil
	}
}

func (e *engine) assessAdmissionChecks() {
	if e.snapshot.Workload == nil || !e.quotaReserved {
		e.setStage(
			v1alpha1.StageAdmissionChecks,
			v1alpha1.StageStateNotStarted,
			v1alpha1.ReasonUnknown,
			"Admission checks are not assessed before quota is reserved.",
		)
		return
	}
	workload := e.snapshot.Workload
	admitted, admittedPresent := findCondition(workload.Conditions, "Admitted")
	admittedKnown := false
	admittedID := ""
	if admittedPresent {
		if !conditionCurrentForGeneration(admitted, workload.Generation) {
			admittedID = e.staleWorkloadConditionEvidence(admitted)
			e.admittedEvidenceID = admittedID
			ids := []string{e.quotaEvidenceID, admittedID}
			e.setStage(
				v1alpha1.StageAdmissionChecks,
				v1alpha1.StageStateUnknown,
				v1alpha1.ReasonUnknown,
				"The Admitted condition belongs to a different Workload generation.",
				ids...,
			)
			e.addFinding(
				v1alpha1.ReasonUnknown,
				v1alpha1.StageAdmissionChecks,
				v1alpha1.StageStateUnknown,
				v1alpha1.OutcomeUnknown,
				v1alpha1.SeverityWarning,
				v1alpha1.ConfidenceUnknown,
				"The current Workload admission state is unknown.",
				"The collected Admitted condition does not match the Workload generation.",
				ids,
				objectCommands(workload.Reference),
				nil,
			)
			return
		}
		admittedID = e.conditionEvidence(workload.Reference, admitted)
		e.admittedEvidenceID = admittedID
		if conditionTrue(admitted) {
			e.admitted = true
			admittedKnown = true
		} else if conditionFalse(admitted) {
			admittedKnown = true
		}
	}

	ids := []string{}
	if e.quotaEvidenceID != "" {
		ids = append(ids, e.quotaEvidenceID)
	}
	rejected, retrying, pending, unknown := false, false, false, false
	for _, check := range workload.AdmissionChecks {
		id := e.evidence.Add(v1alpha1.Evidence{
			Source:     workload.Reference,
			Category:   v1alpha1.EvidenceCategoryStatus,
			Field:      "status.admissionChecks[name=" + check.Name + "].state",
			Value:      check.State,
			Confidence: v1alpha1.ConfidenceStructured,
			ObservedAt: check.LastTransitionTime,
			RawMessage: check.Message,
		})
		ids = append(ids, id)
		switch check.State {
		case "Rejected":
			rejected = true
		case "Retry":
			retrying = true
		case "Pending":
			pending = true
		case "Ready":
		default:
			unknown = true
		}
	}
	if admittedID != "" {
		ids = append(ids, admittedID)
	} else {
		admittedID = e.observation(
			workload.Reference,
			v1alpha1.EvidenceCategoryCondition,
			"status.conditions[type=Admitted]",
			"absent",
			v1alpha1.ConfidenceUnknown,
		)
		e.admittedEvidenceID = admittedID
		ids = append(ids, admittedID)
	}

	var reason v1alpha1.ReasonCode
	var state v1alpha1.StageState
	var outcome v1alpha1.Outcome
	var summary string
	switch {
	case e.admitted && (rejected || retrying || pending || unknown):
		e.admitted = false
		reason, state, outcome = v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown, v1alpha1.OutcomeUnknown
		summary = "The admitted condition contradicts one or more admission-check states."
	case rejected:
		reason, state, outcome = v1alpha1.ReasonAdmissionCheckRejected, v1alpha1.StageStateBlocked, v1alpha1.OutcomeBlocked
		summary = "An admission check rejected the Workload."
	case retrying:
		reason, state, outcome = v1alpha1.ReasonAdmissionCheckRetrying, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting
		summary = "An admission check requested a retry."
	case pending:
		reason, state, outcome = v1alpha1.ReasonAdmissionChecksPending, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting
		summary = "An admission check is pending."
	case unknown:
		reason, state, outcome = v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown, v1alpha1.OutcomeUnknown
		summary = "An admission check has an unrecognized state."
	case !admittedKnown:
		reason, state, outcome = v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown, v1alpha1.OutcomeUnknown
		summary = "The Workload admission state is unknown."
	case e.admitted:
		reason, state, outcome = v1alpha1.ReasonAdmissionChecksReady, v1alpha1.StageStateComplete, v1alpha1.OutcomeUnknown
		summary = "Admission checks are ready."
	case len(workload.AdmissionChecks) > 0:
		reason, state, outcome = v1alpha1.ReasonQuotaReservedNotAdmitted, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting
		summary = "Admission checks are ready, but the Workload is not admitted yet."
	default:
		reason, state, outcome = v1alpha1.ReasonQuotaReservedNotAdmitted, v1alpha1.StageStateWaiting, v1alpha1.OutcomeWaiting
		summary = "Quota is reserved, but the Workload is not admitted."
	}
	e.setStage(v1alpha1.StageAdmissionChecks, state, reason, summary, ids...)
	confidence := v1alpha1.ConfidenceStructured
	if reason == v1alpha1.ReasonUnknown {
		confidence = v1alpha1.ConfidenceUnknown
	}
	e.addFinding(
		reason,
		v1alpha1.StageAdmissionChecks,
		state,
		outcome,
		severityForState(state),
		confidence,
		summary,
		"QueueFlight evaluated the ordered Workload admission-check states separately from quota reservation.",
		ids,
		objectCommands(workload.Reference),
		nil,
	)
}

func (e *engine) assessControllerHandoff() {
	if !e.admitted {
		e.setStage(
			v1alpha1.StageControllerHandoff,
			v1alpha1.StageStateNotStarted,
			v1alpha1.ReasonUnknown,
			"The controller handoff starts only after admission.",
		)
		return
	}
	if e.snapshot.Job == nil {
		id := e.observation(
			e.snapshot.Subject,
			v1alpha1.EvidenceCategoryRelationship,
			"owner Job",
			string(e.snapshot.Resolution.JobOwnerState),
			v1alpha1.ConfidenceUnknown,
		)
		ids := []string{e.admittedEvidenceID, id}
		e.setStage(v1alpha1.StageControllerHandoff, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "The admitted Workload's Job is unavailable.", ids...)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageControllerHandoff,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The Job controller handoff cannot be inspected.",
			"The Workload owner is absent or unsupported in QueueFlight v0.1.",
			ids,
			objectCommands(e.snapshot.Subject),
			nil,
		)
		return
	}
	job := e.snapshot.Job
	if usesUnsupportedJobController(job) {
		id := e.observation(
			job.Reference,
			v1alpha1.EvidenceCategorySpec,
			"spec.managedBy",
			*job.ManagedBy,
			v1alpha1.ConfidenceStructured,
		)
		ids := []string{e.admittedEvidenceID, id}
		e.setStage(
			v1alpha1.StageControllerHandoff,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"The Job uses a controller that QueueFlight v0.1 does not support.",
			ids...,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StageControllerHandoff,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceStructured,
			"The Job controller handoff is unsupported.",
			"Job spec.managedBy selects a custom controller, so QueueFlight cannot infer handoff from spec.suspend.",
			ids,
			objectCommands(job.Reference),
			[]string{"QueueFlight v0.1 only interprets controller handoff for the built-in Kubernetes Job controller."},
		)
		return
	}
	suspended := job.Suspend != nil && *job.Suspend
	value := "nil (Kubernetes default is false)"
	if job.Suspend != nil {
		value = fmt.Sprintf("%t", *job.Suspend)
	}
	id := e.observation(
		job.Reference,
		v1alpha1.EvidenceCategorySpec,
		"spec.suspend",
		value,
		v1alpha1.ConfidenceStructured,
	)
	if suspended {
		ids := []string{e.admittedEvidenceID, id}
		e.setStage(v1alpha1.StageControllerHandoff, v1alpha1.StageStateBlocked, v1alpha1.ReasonControllerHandoffPending, "The admitted Workload's Job is still suspended.", ids...)
		e.addFinding(
			v1alpha1.ReasonControllerHandoffPending,
			v1alpha1.StageControllerHandoff,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			v1alpha1.ConfidenceStructured,
			"The Workload is admitted, but the Job is still suspended.",
			"Workload Admitted=True while Job spec.suspend is True.",
			ids,
			objectCommands(job.Reference),
			[]string{"QueueFlight is read-only and will not unsuspend or patch the Job."},
		)
		return
	}
	e.jobUnsuspended = true
	ids := []string{e.admittedEvidenceID, id}
	e.setStage(v1alpha1.StageControllerHandoff, v1alpha1.StageStateComplete, v1alpha1.ReasonJobUnsuspended, "The Job is unsuspended.", ids...)
	e.addFinding(
		v1alpha1.ReasonJobUnsuspended,
		v1alpha1.StageControllerHandoff,
		v1alpha1.StageStateComplete,
		v1alpha1.OutcomeUnknown,
		v1alpha1.SeverityInfo,
		v1alpha1.ConfidenceStructured,
		"The Job controller handoff is complete.",
		"Job spec.suspend has false/default-false semantics.",
		ids,
		nil,
		nil,
	)
}

func outcomeForState(state v1alpha1.StageState) v1alpha1.Outcome {
	switch state {
	case v1alpha1.StageStateBlocked:
		return v1alpha1.OutcomeBlocked
	case v1alpha1.StageStateWaiting:
		return v1alpha1.OutcomeWaiting
	default:
		return v1alpha1.OutcomeUnknown
	}
}

func severityForState(state v1alpha1.StageState) v1alpha1.Severity {
	switch state {
	case v1alpha1.StageStateBlocked:
		return v1alpha1.SeverityError
	case v1alpha1.StageStateWaiting, v1alpha1.StageStateUnknown:
		return v1alpha1.SeverityWarning
	default:
		return v1alpha1.SeverityInfo
	}
}
