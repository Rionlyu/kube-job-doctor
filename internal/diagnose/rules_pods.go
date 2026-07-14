package diagnose

import (
	"fmt"
	"strings"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/messageparse"
)

func (e *engine) assessPodScheduling() {
	observedPodsFromUnsupportedController := usesUnsupportedJobController(e.snapshot.Job) &&
		e.snapshot.Resolution.PodsState == v1alpha1.ResolutionFound && len(e.snapshot.Pods) != 0
	if !e.jobUnsuspended && !observedPodsFromUnsupportedController {
		e.setStage(
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateNotStarted,
			v1alpha1.ReasonUnknown,
			"Pod scheduling starts after the admitted Job is unsuspended.",
		)
		return
	}
	podsFound := e.snapshot.Resolution.PodsState == v1alpha1.ResolutionFound && len(e.snapshot.Pods) != 0
	podsAbsent := e.snapshot.Resolution.PodsState == v1alpha1.ResolutionAbsent && len(e.snapshot.Pods) == 0
	if !podsFound && !podsAbsent {
		value := fmt.Sprintf("%s (podCount=%d)", e.snapshot.Resolution.PodsState, len(e.snapshot.Pods))
		id := e.observation(
			e.snapshot.Job.Reference,
			v1alpha1.EvidenceCategoryRelationship,
			"resolution.podsState",
			value,
			v1alpha1.ConfidenceUnknown,
		)
		e.setStage(
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateUnknown,
			v1alpha1.ReasonUnknown,
			"Owned Pods were not conclusively collected.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonUnknown,
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateUnknown,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceUnknown,
			"The current Pod scheduling state is unknown.",
			"The snapshot does not prove that owned Pods were found or absent.",
			[]string{id},
			objectCommands(e.snapshot.Job.Reference),
			nil,
		)
		return
	}
	if podsAbsent {
		id := e.observation(
			e.snapshot.Job.Reference,
			v1alpha1.EvidenceCategoryRelationship,
			"owned Pods",
			"none observed",
			v1alpha1.ConfidenceObserved,
		)
		e.setStage(
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateWaiting,
			v1alpha1.ReasonControllerHandoffPending,
			"The Job is unsuspended, but no owned Pods were observed.",
			id,
		)
		e.addFinding(
			v1alpha1.ReasonControllerHandoffPending,
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateWaiting,
			v1alpha1.OutcomeWaiting,
			v1alpha1.SeverityWarning,
			v1alpha1.ConfidenceObserved,
			"The Job is unsuspended, but no Pods were created.",
			"Job Doctor found no UID-verified Pods owned by the Job.",
			[]string{id},
			objectCommands(e.snapshot.Job.Reference),
			[]string{"Job Doctor does not use an arbitrary age threshold to decide whether controller handoff is late."},
		)
		return
	}

	type blocker struct {
		reason     v1alpha1.ReasonCode
		evidenceID []string
		summary    string
	}
	blockers := []blocker{}
	scheduledEvidence := []string{}
	for _, pod := range e.snapshot.Pods {
		if pod.PodScheduled == nil {
			if podReachedScheduling(pod) {
				id := e.observation(
					pod.Reference,
					v1alpha1.EvidenceCategoryStatus,
					"status.phase",
					pod.Phase,
					v1alpha1.ConfidenceObserved,
				)
				scheduledEvidence = append(scheduledEvidence, id)
			}
			continue
		}
		condition := *pod.PodScheduled
		conditionID := e.conditionEvidence(pod.Reference, condition)
		if conditionTrue(condition) || podReachedScheduling(pod) {
			scheduledEvidence = append(scheduledEvidence, conditionID)
			continue
		}
		if !conditionFalse(condition) || condition.Reason != "Unschedulable" {
			continue
		}

		reason := v1alpha1.ReasonPodUnschedulable
		confidence := v1alpha1.ConfidenceStructured
		summary := "A Pod is unschedulable."
		explanation := "The current PodScheduled condition is False with reason Unschedulable."
		ids := []string{conditionID}
		event, ok := e.newestFailedSchedulingEvent(pod.Reference.UID)
		if ok {
			parsed := messageparse.Result{}
			supportedScheduler := builtInSchedulerEvidence(pod, event)
			if supportedScheduler {
				parsed = messageparse.Parse(event.Message, e.snapshot.KubernetesServerVersion)
			}
			eventConfidence := v1alpha1.ConfidenceObserved
			if parsed.Matched {
				eventConfidence = v1alpha1.ConfidenceMessageDerived
			}
			eventID := e.eventEvidence(event, eventConfidence)
			ids = append(ids, eventID)
			if supportedScheduler {
				if parsed.Matched {
					reason = parsed.Reason
					confidence = v1alpha1.ConfidenceMessageDerived
					summary, explanation = schedulingMessage(reason, parsed.Attributes)
				} else {
					explanation += " The newest FailedScheduling Event is preserved, but its message is not safely classified."
				}
			} else {
				explanation += " The newest FailedScheduling Event is preserved, but Job Doctor does not parse scheduler messages without matching built-in scheduler identities."
			}
		}
		e.addFinding(
			reason,
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateBlocked,
			v1alpha1.OutcomeBlocked,
			v1alpha1.SeverityError,
			confidence,
			summary,
			explanation,
			ids,
			podCommands(pod),
			schedulingLimitations(reason),
		)
		blockers = append(blockers, blocker{reason: reason, evidenceID: ids, summary: summary})
	}
	if len(blockers) != 0 {
		e.podsScheduled = len(scheduledEvidence) != 0
		selected := blockers[0]
		for _, candidate := range blockers[1:] {
			if reasonRank(candidate.reason) < reasonRank(selected.reason) {
				selected = candidate
			}
		}
		e.setStage(
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateBlocked,
			selected.reason,
			selected.summary,
			selected.evidenceID...,
		)
		return
	}
	if len(scheduledEvidence) != 0 {
		e.podsScheduled = true
		e.setStage(
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateComplete,
			v1alpha1.ReasonPodsCreated,
			"At least one current Pod reached scheduling.",
			scheduledEvidence...,
		)
		e.addFinding(
			v1alpha1.ReasonPodsCreated,
			v1alpha1.StagePodScheduling,
			v1alpha1.StageStateComplete,
			v1alpha1.OutcomeUnknown,
			v1alpha1.SeverityInfo,
			v1alpha1.ConfidenceStructured,
			"Pod scheduling completed.",
			"At least one current Pod has PodScheduled=True or a phase that requires prior scheduling.",
			scheduledEvidence,
			nil,
			nil,
		)
		return
	}
	id := e.observation(
		e.snapshot.Pods[0].Reference,
		v1alpha1.EvidenceCategoryStatus,
		"status.phase",
		e.snapshot.Pods[0].Phase,
		v1alpha1.ConfidenceUnknown,
	)
	e.setStage(v1alpha1.StagePodScheduling, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "Pod scheduling state is unknown.", id)
	e.addFinding(
		v1alpha1.ReasonUnknown,
		v1alpha1.StagePodScheduling,
		v1alpha1.StageStateUnknown,
		v1alpha1.OutcomeUnknown,
		v1alpha1.SeverityWarning,
		v1alpha1.ConfidenceUnknown,
		"Pod scheduling state is unknown.",
		"No current PodScheduled condition safely identifies scheduling success or failure.",
		[]string{id},
		podCommands(e.snapshot.Pods[0]),
		nil,
	)
}

func builtInSchedulerEvidence(pod v1alpha1.Pod, event v1alpha1.Event) bool {
	schedulerName := pod.Scheduling.SchedulerName
	if schedulerName == "" {
		schedulerName = "default-scheduler"
	}
	if schedulerName != "default-scheduler" {
		return false
	}
	return event.ReportingController == "default-scheduler"
}

func (e *engine) newestFailedSchedulingEvent(podUID string) (v1alpha1.Event, bool) {
	var found v1alpha1.Event
	ok := false
	for _, event := range e.snapshot.Events {
		if event.InvolvedObject.UID != podUID || event.Reason != "FailedScheduling" {
			continue
		}
		if !ok || event.ObservedTime >= found.ObservedTime {
			found = event
			ok = true
		}
	}
	return found, ok
}

func schedulingMessage(
	reason v1alpha1.ReasonCode,
	attributes []v1alpha1.NamedValue,
) (string, string) {
	switch reason {
	case v1alpha1.ReasonInsufficientResources:
		resourceName := ""
		for _, attribute := range attributes {
			if attribute.Name == "resource" {
				resourceName = attribute.Value
				break
			}
		}
		if resourceName != "" {
			return "A Pod is unschedulable because the scheduler reported insufficient resources.",
				fmt.Sprintf("The newest FailedScheduling Event contains an insufficient-resource fragment for %q.", resourceName)
		}
		return "A Pod is unschedulable because the scheduler reported insufficient resources.",
			"The newest FailedScheduling Event contains a recognized insufficient-resource fragment."
	case v1alpha1.ReasonUntoleratedTaint:
		return "A Pod is blocked by an untolerated taint.",
			"The newest FailedScheduling Event contains a recognized untolerated-taint fragment."
	case v1alpha1.ReasonNodeAffinityMismatch:
		return "A Pod does not match node affinity or selector constraints.",
			"The newest FailedScheduling Event contains a recognized affinity/selector fragment."
	case v1alpha1.ReasonTopologySpreadUnsatisfied:
		return "A Pod cannot satisfy its topology-spread constraints.",
			"The newest FailedScheduling Event contains a recognized topology-spread fragment."
	case v1alpha1.ReasonVolumeBindingFailed:
		return "A Pod is waiting on volume binding.",
			"The newest FailedScheduling Event contains a recognized volume-binding fragment."
	default:
		return "A Pod is unschedulable.", "The current Pod condition reports Unschedulable."
	}
}

func schedulingLimitations(reason v1alpha1.ReasonCode) []string {
	if reason == v1alpha1.ReasonPodUnschedulable || reason == v1alpha1.ReasonUnknown {
		return nil
	}
	return []string{
		"This subcategory is parsed from a version-sensitive scheduler Event message.",
		"Job Doctor does not collect Nodes, simulate kube-scheduler, or claim resource fragmentation.",
	}
}

func (e *engine) assessContainerStartup() {
	if !e.podsScheduled {
		e.setStage(
			v1alpha1.StageContainerStartup,
			v1alpha1.StageStateNotStarted,
			v1alpha1.ReasonUnknown,
			"Container startup follows Pod scheduling.",
		)
		return
	}
	type currentIssue struct {
		reason v1alpha1.ReasonCode
		state  v1alpha1.StageState
		pod    v1alpha1.Pod
		status v1alpha1.ContainerStatus
		id     string
	}
	issues := []currentIssue{}
	for _, pod := range e.snapshot.Pods {
		if !podReachedScheduling(pod) {
			continue
		}
		for _, status := range pod.ContainerStatuses {
			reason, state := classifyContainerStatus(status)
			if reason == "" {
				continue
			}
			value := status.WaitingReason
			if value == "" {
				value = status.TerminatedReason
			}
			if status.TerminatedExitCode != nil {
				value = fmt.Sprintf("%s (exitCode=%d)", value, *status.TerminatedExitCode)
			}
			id := e.observation(
				pod.Reference,
				v1alpha1.EvidenceCategoryStatus,
				"status.containerStatuses[name="+status.Name+"].state",
				value,
				v1alpha1.ConfidenceObserved,
			)
			issues = append(issues, currentIssue{reason: reason, state: state, pod: pod, status: status, id: id})
		}
	}
	if len(issues) == 0 {
		ids := []string{}
		for _, pod := range e.snapshot.Pods {
			if pod.Phase == "Running" || pod.Phase == "Succeeded" {
				ids = append(ids, e.observation(
					pod.Reference,
					v1alpha1.EvidenceCategoryStatus,
					"status.phase",
					pod.Phase,
					v1alpha1.ConfidenceObserved,
				))
			}
		}
		if len(ids) != 0 {
			e.setStage(v1alpha1.StageContainerStartup, v1alpha1.StageStateComplete, v1alpha1.ReasonRunning, "Containers have started.", ids...)
			return
		}
		id := e.observation(
			e.snapshot.Pods[0].Reference,
			v1alpha1.EvidenceCategoryStatus,
			"status.containerStatuses",
			"no current blocker classified",
			v1alpha1.ConfidenceUnknown,
		)
		e.setStage(v1alpha1.StageContainerStartup, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "Container startup state is unknown.", id)
		return
	}

	selected := issues[0]
	for _, issue := range issues[1:] {
		if issue.state == v1alpha1.StageStateBlocked && selected.state != v1alpha1.StageStateBlocked ||
			issue.state == selected.state && reasonRank(issue.reason) < reasonRank(selected.reason) {
			selected = issue
		}
	}
	e.setStage(
		v1alpha1.StageContainerStartup,
		selected.state,
		selected.reason,
		containerSummary(selected.reason, selected.status.Name),
		selected.id,
	)
	for _, issue := range issues {
		e.addFinding(
			issue.reason,
			v1alpha1.StageContainerStartup,
			issue.state,
			outcomeForState(issue.state),
			severityForState(issue.state),
			v1alpha1.ConfidenceObserved,
			containerSummary(issue.reason, issue.status.Name),
			containerExplanation(issue.reason, issue.status),
			[]string{issue.id},
			podCommands(issue.pod),
			nil,
		)
	}
}

func podReachedScheduling(pod v1alpha1.Pod) bool {
	if pod.PodScheduled != nil && conditionTrue(*pod.PodScheduled) {
		return true
	}
	return pod.Phase == "Running" || pod.Phase == "Succeeded" || pod.Phase == "Failed"
}

func classifyContainerStatus(status v1alpha1.ContainerStatus) (v1alpha1.ReasonCode, v1alpha1.StageState) {
	switch status.WaitingReason {
	case "ErrImagePull", "ImagePullBackOff", "InvalidImageName":
		return v1alpha1.ReasonImagePullFailed, v1alpha1.StageStateBlocked
	case "CreateContainerConfigError", "CreateContainerError", "CrashLoopBackOff":
		return v1alpha1.ReasonContainerStartFailed, v1alpha1.StageStateBlocked
	case "":
	default:
		return v1alpha1.ReasonContainerStartPending, v1alpha1.StageStateWaiting
	}
	return "", ""
}

func containerSummary(reason v1alpha1.ReasonCode, name string) string {
	switch reason {
	case v1alpha1.ReasonImagePullFailed:
		return fmt.Sprintf("Container %q cannot pull its image.", name)
	case v1alpha1.ReasonContainerStartFailed:
		return fmt.Sprintf("Container %q failed to start or remain running.", name)
	default:
		return fmt.Sprintf("Container %q is still starting.", name)
	}
}

func containerExplanation(reason v1alpha1.ReasonCode, status v1alpha1.ContainerStatus) string {
	switch reason {
	case v1alpha1.ReasonImagePullFailed:
		return "The current container waiting reason is " + status.WaitingReason + "; the image reference remains redacted."
	case v1alpha1.ReasonContainerStartFailed:
		value := status.WaitingReason
		if value == "" {
			value = status.TerminatedReason
		}
		return "The current container state reports " + value + "."
	default:
		return "The container has a current waiting state without a stronger supported failure reason."
	}
}

func (e *engine) assessRunning() {
	if e.admitted && e.jobUnsuspended && e.snapshot.Workload != nil {
		if condition, ok := findCondition(e.snapshot.Workload.Conditions, "PodsReady"); ok &&
			!conditionCurrentForGeneration(condition, e.snapshot.Workload.Generation) {
			e.staleWorkloadConditionEvidence(condition)
		} else if ok && conditionFalse(condition) &&
			(condition.Reason == "WaitForStart" || condition.Reason == "WaitForRecovery") {
			id := e.conditionEvidence(e.snapshot.Workload.Reference, condition)
			e.podsReadyWaiting = true
			e.setStage(
				v1alpha1.StageRunning,
				v1alpha1.StageStateWaiting,
				v1alpha1.ReasonWaitingForPodsReady,
				"Kueue is waiting for the Workload's Pods to become ready.",
				id,
			)
			e.addFinding(
				v1alpha1.ReasonWaitingForPodsReady,
				v1alpha1.StageRunning,
				v1alpha1.StageStateWaiting,
				v1alpha1.OutcomeWaiting,
				v1alpha1.SeverityWarning,
				v1alpha1.ConfidenceStructured,
				"Kueue is waiting for Pods to become ready.",
				conditionExplanation("The Workload PodsReady condition is False.", condition),
				[]string{id},
				objectCommands(e.snapshot.Workload.Reference),
				nil,
			)
		}
	}

	ids := []string{}
	for _, pod := range e.snapshot.Pods {
		if pod.Phase != "Running" {
			continue
		}
		e.running = true
		ids = append(ids, e.observation(
			pod.Reference,
			v1alpha1.EvidenceCategoryStatus,
			"status.phase",
			pod.Phase,
			v1alpha1.ConfidenceObserved,
		))
	}
	if !e.running {
		if e.podsReadyWaiting {
			return
		}
		e.setStage(v1alpha1.StageRunning, v1alpha1.StageStateNotStarted, v1alpha1.ReasonUnknown, "No current running Pod was observed.")
		return
	}
	if !e.podsReadyWaiting {
		e.setStage(v1alpha1.StageRunning, v1alpha1.StageStateActive, v1alpha1.ReasonRunning, "At least one Pod is running.", ids...)
	}
	e.addFinding(
		v1alpha1.ReasonRunning,
		v1alpha1.StageRunning,
		v1alpha1.StageStateActive,
		v1alpha1.OutcomeRunning,
		v1alpha1.SeverityInfo,
		v1alpha1.ConfidenceObserved,
		"The workload is running.",
		"At least one current UID-verified Pod has phase Running.",
		ids,
		nil,
		nil,
	)
}

func (e *engine) assessTerminal() {
	type terminalFact struct {
		reason      v1alpha1.ReasonCode
		outcome     v1alpha1.Outcome
		source      v1alpha1.ObjectReference
		condition   v1alpha1.Condition
		summary     string
		explanation string
	}
	var fact *terminalFact
	if e.snapshot.Job != nil {
		failed, failedPresent := findCondition(e.snapshot.Job.Conditions, "Failed")
		complete, completePresent := findCondition(e.snapshot.Job.Conditions, "Complete")
		failedCurrent := failedPresent && conditionTrue(failed)
		completeCurrent := completePresent && conditionTrue(complete)
		if failedCurrent && completeCurrent {
			ids := []string{
				e.conditionEvidence(e.snapshot.Job.Reference, failed),
				e.conditionEvidence(e.snapshot.Job.Reference, complete),
			}
			e.setStage(
				v1alpha1.StageTerminal,
				v1alpha1.StageStateUnknown,
				v1alpha1.ReasonUnknown,
				"The Job has conflicting terminal conditions.",
				ids...,
			)
			e.addFinding(
				v1alpha1.ReasonUnknown,
				v1alpha1.StageTerminal,
				v1alpha1.StageStateUnknown,
				v1alpha1.OutcomeUnknown,
				v1alpha1.SeverityWarning,
				v1alpha1.ConfidenceUnknown,
				"The Job terminal result is contradictory.",
				"Both Job Complete=True and Failed=True were collected; Job Doctor will not choose one.",
				ids,
				objectCommands(e.snapshot.Job.Reference),
				nil,
			)
			e.addLimitation("Conflicting current conditions are preserved and reported as Unknown instead of choosing one arbitrarily.")
			return
		}
		if failedCurrent {
			fact = &terminalFact{
				reason: v1alpha1.ReasonFailed, outcome: v1alpha1.OutcomeFailed,
				source: e.snapshot.Job.Reference, condition: failed,
				summary: "The Job failed.", explanation: conditionExplanation("The Job Failed condition is True.", failed),
			}
		} else if completeCurrent {
			fact = &terminalFact{
				reason: v1alpha1.ReasonSucceeded, outcome: v1alpha1.OutcomeSucceeded,
				source: e.snapshot.Job.Reference, condition: complete,
				summary: "The Job succeeded.", explanation: "The Job Complete condition is True.",
			}
		}
	}
	if fact == nil && e.snapshot.Workload != nil {
		if condition, ok := findCondition(e.snapshot.Workload.Conditions, "Finished"); ok && conditionTrue(condition) {
			if !conditionCurrentForGeneration(condition, e.snapshot.Workload.Generation) {
				id := e.staleWorkloadConditionEvidence(condition)
				e.setStage(
					v1alpha1.StageTerminal,
					v1alpha1.StageStateUnknown,
					v1alpha1.ReasonUnknown,
					"The Finished condition belongs to a different Workload generation.",
					id,
				)
				return
			}
			switch strings.ToLower(condition.Reason) {
			case "failed":
				fact = &terminalFact{
					reason: v1alpha1.ReasonFailed, outcome: v1alpha1.OutcomeFailed,
					source: e.snapshot.Workload.Reference, condition: condition,
					summary: "The Workload finished with failure.", explanation: conditionExplanation("The Workload Finished condition is True.", condition),
				}
			case "succeeded":
				fact = &terminalFact{
					reason: v1alpha1.ReasonSucceeded, outcome: v1alpha1.OutcomeSucceeded,
					source: e.snapshot.Workload.Reference, condition: condition,
					summary: "The Workload succeeded.", explanation: "The Workload Finished condition reports Succeeded.",
				}
			default:
				id := e.conditionEvidence(e.snapshot.Workload.Reference, condition)
				e.setStage(v1alpha1.StageTerminal, v1alpha1.StageStateUnknown, v1alpha1.ReasonUnknown, "The Workload is finished with an unrecognized reason.", id)
				e.addFinding(
					v1alpha1.ReasonUnknown,
					v1alpha1.StageTerminal,
					v1alpha1.StageStateUnknown,
					v1alpha1.OutcomeUnknown,
					v1alpha1.SeverityWarning,
					v1alpha1.ConfidenceUnknown,
					"The Workload is finished, but the result is unknown.",
					"The upstream Finished reason is preserved without inventing a success/failure mapping.",
					[]string{id},
					objectCommands(e.snapshot.Workload.Reference),
					nil,
				)
				return
			}
		}
	}
	if fact == nil {
		e.setStage(v1alpha1.StageTerminal, v1alpha1.StageStateNotStarted, v1alpha1.ReasonUnknown, "No terminal condition is True.")
		return
	}
	id := e.conditionEvidence(fact.source, fact.condition)
	e.setStage(v1alpha1.StageTerminal, v1alpha1.StageStateComplete, fact.reason, fact.summary, id)
	severity := v1alpha1.SeverityInfo
	if fact.reason == v1alpha1.ReasonFailed {
		severity = v1alpha1.SeverityError
	}
	e.addFinding(
		fact.reason,
		v1alpha1.StageTerminal,
		v1alpha1.StageStateComplete,
		fact.outcome,
		severity,
		v1alpha1.ConfidenceStructured,
		fact.summary,
		fact.explanation,
		[]string{id},
		objectCommands(fact.source),
		nil,
	)
}
