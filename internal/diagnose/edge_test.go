package diagnose

import (
	"context"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestLineageResolutionFindings(t *testing.T) {
	t.Run("workload not created", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Workload = nil
		snapshot.Resolution.WorkloadState = v1alpha1.ResolutionAbsent
		snapshot.Resolution.QueueNameSource = v1alpha1.QueueNameSourceJobLabel
		report := diagnoseSnapshot(t, snapshot)
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonWorkloadNotCreated {
			t.Fatalf("reason = %q", got)
		}
	})

	t.Run("multiple workloads", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Workload = nil
		snapshot.Resolution.WorkloadState = v1alpha1.ResolutionAmbiguous
		snapshot.Resolution.WorkloadCandidates = []v1alpha1.ObjectReference{
			{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload", Namespace: "research", Name: "second", UID: "wl-2"},
			{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload", Namespace: "research", Name: "first", UID: "wl-1"},
		}
		report := diagnoseSnapshot(t, snapshot)
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonMultipleWorkloadsFound {
			t.Fatalf("reason = %q", got)
		}
	})
}

func TestQueueResolutionFindings(t *testing.T) {
	tests := []struct {
		name       string
		edit       func(*v1alpha1.WorkloadSnapshot)
		wantReason v1alpha1.ReasonCode
		wantState  v1alpha1.StageState
	}{
		{
			name: "queue name missing",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Resolution.QueueName = ""
				snapshot.Resolution.QueueNameSource = v1alpha1.QueueNameSourceNone
				snapshot.Resolution.LocalQueueState = v1alpha1.ResolutionNotCollected
				snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionNotCollected
				snapshot.LocalQueue = nil
				snapshot.ClusterQueue = nil
			},
			wantReason: v1alpha1.ReasonQueueNameMissing,
			wantState:  v1alpha1.StageStateBlocked,
		},
		{
			name: "local queue inactive",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.LocalQueue.Conditions[0] = v1alpha1.Condition{Type: "Active", Status: "False", Reason: "ClusterQueueDoesNotExist"}
			},
			wantReason: v1alpha1.ReasonLocalQueueInactive,
			wantState:  v1alpha1.StageStateBlocked,
		},
		{
			name: "local queue stopped",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.LocalQueue.StopPolicy = "HoldAndDrain"
			},
			wantReason: v1alpha1.ReasonLocalQueueInactive,
			wantState:  v1alpha1.StageStateBlocked,
		},
		{
			name: "local queue active unknown",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.LocalQueue.Conditions = []v1alpha1.Condition{}
			},
			wantReason: v1alpha1.ReasonUnknown,
			wantState:  v1alpha1.StageStateUnknown,
		},
		{
			name: "local queue stale active condition",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				stale := snapshot.LocalQueue.Generation - 1
				snapshot.LocalQueue.Conditions[0].ObservedGeneration = &stale
			},
			wantReason: v1alpha1.ReasonUnknown,
			wantState:  v1alpha1.StageStateUnknown,
		},
		{
			name: "cluster queue missing",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.ClusterQueue = nil
				snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionAbsent
			},
			wantReason: v1alpha1.ReasonClusterQueueNotFound,
			wantState:  v1alpha1.StageStateBlocked,
		},
		{
			name: "cluster queue inactive",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.ClusterQueue.Conditions[0] = v1alpha1.Condition{Type: "Active", Status: "False", Reason: "FlavorNotFound"}
			},
			wantReason: v1alpha1.ReasonClusterQueueInactive,
			wantState:  v1alpha1.StageStateBlocked,
		},
		{
			name: "cluster queue active unknown",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.ClusterQueue.Conditions = []v1alpha1.Condition{}
			},
			wantReason: v1alpha1.ReasonUnknown,
			wantState:  v1alpha1.StageStateUnknown,
		},
		{
			name: "cluster queue stale active condition",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				stale := snapshot.ClusterQueue.Generation - 1
				snapshot.ClusterQueue.Conditions[0].ObservedGeneration = &stale
			},
			wantReason: v1alpha1.ReasonUnknown,
			wantState:  v1alpha1.StageStateUnknown,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			stopPods(&snapshot)
			test.edit(&snapshot)
			report := diagnoseSnapshot(t, snapshot)
			finding := primaryFinding(t, report)
			if test.wantReason == v1alpha1.ReasonUnknown {
				assessment := stage(t, report, v1alpha1.StageQueueResolution)
				if assessment.Reason != test.wantReason || assessment.State != test.wantState {
					t.Fatalf("queue stage = %#v", assessment)
				}
				return
			}
			if finding.Reason != test.wantReason || finding.State != test.wantState {
				t.Fatalf("primary = %#v", finding)
			}
		})
	}
}

func TestAdmissionReadyAndMissingAdmittedState(t *testing.T) {
	t.Run("ready checks wait for admitted", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		setWorkloadCondition(&snapshot, "Admitted", "False", "AdmissionChecks")
		snapshot.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
			Name: "check-a", State: "Ready", PodSetNames: []string{},
		}}
		report := diagnoseSnapshot(t, snapshot)
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonQuotaReservedNotAdmitted {
			t.Fatalf("reason = %q", got)
		}
	})

	t.Run("admitted without checks is ready", func(t *testing.T) {
		report := diagnoseSnapshot(t, baseSnapshot(t))
		assessment := stage(t, report, v1alpha1.StageAdmissionChecks)
		if assessment.State != v1alpha1.StageStateComplete || assessment.Reason != v1alpha1.ReasonAdmissionChecksReady {
			t.Fatalf("admission stage = %#v", assessment)
		}
	})

	t.Run("missing admitted condition does not imply admission", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		conditions := []v1alpha1.Condition{}
		for _, condition := range snapshot.Workload.Conditions {
			if condition.Type != "Admitted" {
				conditions = append(conditions, condition)
			}
		}
		snapshot.Workload.Conditions = conditions
		report := diagnoseSnapshot(t, snapshot)
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonUnknown {
			t.Fatalf("reason = %q", got)
		}
	})
}

func TestFailedSchedulingEvidenceAndConservativeFallback(t *testing.T) {
	snapshot := baseSnapshot(t)
	snapshot.Pods[0].Phase = "Pending"
	snapshot.Pods[0].PodScheduled = &v1alpha1.Condition{
		Type: "PodScheduled", Status: "False", Reason: "Unschedulable",
	}
	const rawMessage = "0/3 nodes are available: an unfamiliar future scheduler message"
	snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(snapshot.Pods[0], rawMessage)}
	snapshot.Resolution.EventsState = v1alpha1.ResolutionFound

	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonPodUnschedulable || primary.Confidence != v1alpha1.ConfidenceStructured {
		t.Fatalf("primary = %#v", primary)
	}
	found := false
	for _, item := range report.Evidence {
		if item.RawMessage != rawMessage {
			continue
		}
		found = true
		if item.Confidence != v1alpha1.ConfidenceObserved || item.VersionSensitive {
			t.Fatalf("event evidence = %#v", item)
		}
	}
	if !found {
		t.Fatal("raw FailedScheduling Event was not preserved")
	}
}

func TestFailedSchedulingMessageParsingRequiresBuiltInSchedulerIdentity(t *testing.T) {
	tests := []struct {
		name       string
		scheduler  string
		reporter   string
		wantReason v1alpha1.ReasonCode
	}{
		{name: "defaulted scheduler", scheduler: "", reporter: "default-scheduler", wantReason: v1alpha1.ReasonInsufficientResources},
		{name: "built-in scheduler", scheduler: "default-scheduler", reporter: "default-scheduler", wantReason: v1alpha1.ReasonInsufficientResources},
		{name: "kube scheduler reporter alias", scheduler: "default-scheduler", reporter: "kube-scheduler", wantReason: v1alpha1.ReasonPodUnschedulable},
		{name: "custom pod scheduler", scheduler: "example.com/scheduler", reporter: "default-scheduler", wantReason: v1alpha1.ReasonPodUnschedulable},
		{name: "custom event reporter", scheduler: "default-scheduler", reporter: "example.com/scheduler", wantReason: v1alpha1.ReasonPodUnschedulable},
		{name: "missing event reporter", scheduler: "default-scheduler", reporter: "", wantReason: v1alpha1.ReasonPodUnschedulable},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			snapshot.Pods[0].Phase = "Pending"
			snapshot.Pods[0].Scheduling.SchedulerName = test.scheduler
			snapshot.Pods[0].PodScheduled = &v1alpha1.Condition{
				Type: "PodScheduled", Status: "False", Reason: "Unschedulable",
			}
			event := failedSchedulingEvent(snapshot.Pods[0], "0/1 nodes are available: 1 Insufficient cpu.")
			event.ReportingController = test.reporter
			snapshot.Events = []v1alpha1.Event{event}
			snapshot.Resolution.EventsState = v1alpha1.ResolutionFound

			report := diagnoseSnapshot(t, snapshot)
			primary := primaryFinding(t, report)
			if primary.Reason != test.wantReason {
				t.Fatalf("reason = %q, want %q", primary.Reason, test.wantReason)
			}
			if test.wantReason == v1alpha1.ReasonPodUnschedulable && primary.Confidence != v1alpha1.ConfidenceStructured {
				t.Fatalf("confidence = %q, want structured", primary.Confidence)
			}
			eventEvidence := evidenceWithMessage(t, report.Evidence, event.Message)
			if test.wantReason == v1alpha1.ReasonPodUnschedulable {
				if eventEvidence.Confidence != v1alpha1.ConfidenceObserved || eventEvidence.VersionSensitive {
					t.Fatalf("custom/unrecognized scheduler evidence = %#v", eventEvidence)
				}
			} else if eventEvidence.Confidence != v1alpha1.ConfidenceMessageDerived || !eventEvidence.VersionSensitive {
				t.Fatalf("parsed scheduler evidence = %#v", eventEvidence)
			}
		})
	}
}

func TestHistoricalEventsRemainEvidenceButNotPrimary(t *testing.T) {
	snapshot := baseSnapshot(t)
	const rawMessage = "0/1 nodes are available: 1 Insufficient cpu."
	snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(snapshot.Pods[0], rawMessage)}
	snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
	report := diagnoseSnapshot(t, snapshot)
	if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonRunning {
		t.Fatalf("reason = %q", got)
	}
	eventEvidence := evidenceWithMessage(t, report.Evidence, rawMessage)
	if eventEvidence.Confidence != v1alpha1.ConfidenceObserved || eventEvidence.VersionSensitive {
		t.Fatalf("historical Event evidence = %#v", eventEvidence)
	}
	if strings.Contains(strings.Join(report.Limitations, "\n"), "message classifications are version-sensitive") {
		t.Fatal("unparsed historical Event added a message-derived limitation")
	}
}

func evidenceWithMessage(t *testing.T, evidence []v1alpha1.Evidence, message string) v1alpha1.Evidence {
	t.Helper()
	for _, item := range evidence {
		if item.RawMessage == message {
			return item
		}
	}
	t.Fatalf("evidence with raw message %q not found", message)
	return v1alpha1.Evidence{}
}

func TestUnknownFinishedReasonIsPrimaryTerminalFact(t *testing.T) {
	snapshot := baseSnapshot(t)
	snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
		Type: "Finished", Status: "True", Reason: "OwnerNotFound",
	})
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageTerminal {
		t.Fatalf("primary = %#v", primary)
	}
}

func TestPinnedKueuePendingMessages(t *testing.T) {
	tests := []struct {
		name       string
		message    string
		wantReason v1alpha1.ReasonCode
		wantState  v1alpha1.StageState
		confidence v1alpha1.Confidence
	}{
		{
			name:       "waiting for unused quota",
			message:    "couldn't assign flavors to pod set one: insufficient unused quota for cpu in flavor default, 1 more needed",
			wantReason: v1alpha1.ReasonWaitingForQuota, wantState: v1alpha1.StageStateWaiting,
			confidence: v1alpha1.ConfidenceMessageDerived,
		},
		{
			name: "exceeds maximum capacity",
			message: "couldn't assign flavors to pod set one: insufficient quota for cpu in flavor default, " +
				"previously considered podsets requests (0) + current podset request (3) > maximum capacity (2)",
			wantReason: v1alpha1.ReasonExceedsMaxQuota, wantState: v1alpha1.StageStateBlocked,
			confidence: v1alpha1.ConfidenceMessageDerived,
		},
		{
			name:       "topology level unavailable",
			message:    `couldn't assign flavors to pod set one: Flavor "tas-default" does not contain the requested level`,
			wantReason: v1alpha1.ReasonTopologyPlacementFailed, wantState: v1alpha1.StageStateBlocked,
			confidence: v1alpha1.ConfidenceMessageDerived,
		},
		{
			name:       "unrecognized pending detail remains unknown",
			message:    "Workload namespace doesn't match ClusterQueue selector",
			wantReason: v1alpha1.ReasonUnknown, wantState: v1alpha1.StageStateUnknown,
			confidence: v1alpha1.ConfidenceUnknown,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			stopPods(&snapshot)
			setWorkloadCondition(&snapshot, "QuotaReserved", "False", "Pending")
			setWorkloadCondition(&snapshot, "Admitted", "False", "Pending")
			for index := range snapshot.Workload.Conditions {
				if snapshot.Workload.Conditions[index].Type == "QuotaReserved" {
					snapshot.Workload.Conditions[index].Message = test.message
				}
			}
			report := diagnoseSnapshot(t, snapshot)
			primary := primaryFinding(t, report)
			if primary.Reason != test.wantReason || primary.State != test.wantState || primary.Confidence != test.confidence {
				t.Fatalf("primary = %#v", primary)
			}
		})
	}
}

func TestContradictoryAdmissionStateIsUnknown(t *testing.T) {
	snapshot := baseSnapshot(t)
	stopPods(&snapshot)
	snapshot.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
		Name: "check-a", State: "Rejected", PodSetNames: []string{},
	}}
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageAdmissionChecks {
		t.Fatalf("primary = %#v", primary)
	}
}

func TestPodsReadyCondition(t *testing.T) {
	snapshot := baseSnapshot(t)
	snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
		Type: "PodsReady", Status: "False", Reason: "WaitForStart",
		Message: "Not all pods are ready or succeeded",
	})
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonWaitingForPodsReady || primary.Stage != v1alpha1.StageRunning {
		t.Fatalf("primary = %#v", primary)
	}
	if got := stage(t, report, v1alpha1.StageRunning).State; got != v1alpha1.StageStateWaiting {
		t.Fatalf("running stage state = %q", got)
	}
}

func TestMixedPodsProduceAllCurrentBlockers(t *testing.T) {
	snapshot := baseSnapshot(t)
	imagePullPod := snapshot.Pods[0]
	imagePullPod.Reference.Name = "a-image-pull"
	imagePullPod.Reference.UID = "image-pull-uid"
	imagePullPod.Phase = "Pending"
	imagePullPod.PodScheduled = &v1alpha1.Condition{Type: "PodScheduled", Status: "True"}
	imagePullPod.ContainerStatuses = []v1alpha1.ContainerStatus{{Name: "trainer", WaitingReason: "ImagePullBackOff"}}
	unschedulablePod := snapshot.Pods[0]
	unschedulablePod.Reference.Name = "z-unschedulable"
	unschedulablePod.Reference.UID = "unschedulable-uid"
	unschedulablePod.Phase = "Pending"
	unschedulablePod.PodScheduled = &v1alpha1.Condition{Type: "PodScheduled", Status: "False", Reason: "Unschedulable"}
	unschedulablePod.ContainerStatuses = []v1alpha1.ContainerStatus{}
	snapshot.Pods = []v1alpha1.Pod{unschedulablePod, imagePullPod}
	snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(
		unschedulablePod,
		"0/2 nodes are available: 2 Insufficient example.com/gpu.",
	)}
	snapshot.Resolution.EventsState = v1alpha1.ResolutionFound

	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonInsufficientResources {
		t.Fatalf("primary = %#v", primary)
	}
	if got := stage(t, report, v1alpha1.StagePodScheduling).Reason; got != primary.Reason {
		t.Fatalf("scheduling stage reason = %q, primary = %q", got, primary.Reason)
	}
	if got := stage(t, report, v1alpha1.StageContainerStartup).Reason; got != v1alpha1.ReasonImagePullFailed {
		t.Fatalf("startup stage reason = %q", got)
	}
	if !findingWithReason(report.Findings, v1alpha1.ReasonImagePullFailed) {
		t.Fatal("image-pull finding missing from mixed Pod diagnosis")
	}
}

func TestPreemptionOverridesTransientRunningState(t *testing.T) {
	snapshot := baseSnapshot(t)
	snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
		Type: "Preempted", Status: "True", Reason: "InClusterQueue",
	})
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonWorkloadPreempted {
		t.Fatalf("primary = %#v", primary)
	}
	if got := stage(t, report, v1alpha1.StageQuotaReservation).Reason; got != primary.Reason {
		t.Fatalf("quota stage reason = %q", got)
	}
}

func TestApplicationExitIsNotAStartupFailure(t *testing.T) {
	snapshot := baseSnapshot(t)
	exitCode := int32(1)
	snapshot.Pods[0].Phase = "Failed"
	snapshot.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{
		Name: "trainer", TerminatedReason: "Error", TerminatedExitCode: &exitCode,
	}}
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonUnknown {
		t.Fatalf("primary = %#v", primary)
	}
	if findingWithReason(report.Findings, v1alpha1.ReasonContainerStartFailed) {
		t.Fatal("application exit was incorrectly classified as a startup failure")
	}
}

func TestNotCollectedRelationshipsRemainUnknown(t *testing.T) {
	t.Run("local queue", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.LocalQueue = nil
		snapshot.ClusterQueue = nil
		snapshot.Resolution.LocalQueueState = v1alpha1.ResolutionNotCollected
		snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionNotCollected
		report := diagnoseSnapshot(t, snapshot)
		assessment := stage(t, report, v1alpha1.StageQueueResolution)
		if assessment.Reason != v1alpha1.ReasonUnknown || assessment.State != v1alpha1.StageStateUnknown {
			t.Fatalf("queue stage = %#v", assessment)
		}
		if findingWithReason(report.Findings, v1alpha1.ReasonLocalQueueNotFound) {
			t.Fatal("not-collected LocalQueue was reported as absent")
		}
	})

	t.Run("cluster queue", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.ClusterQueue = nil
		snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionNotCollected
		report := diagnoseSnapshot(t, snapshot)
		assessment := stage(t, report, v1alpha1.StageQueueResolution)
		if assessment.Reason != v1alpha1.ReasonUnknown || assessment.State != v1alpha1.StageStateUnknown {
			t.Fatalf("queue stage = %#v", assessment)
		}
		if findingWithReason(report.Findings, v1alpha1.ReasonClusterQueueNotFound) {
			t.Fatal("not-collected ClusterQueue was reported as absent")
		}
	})

	t.Run("pods", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Resolution.PodsState = v1alpha1.ResolutionNotCollected
		report := diagnoseSnapshot(t, snapshot)
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StagePodScheduling {
			t.Fatalf("primary = %#v", primary)
		}
		if findingWithReason(report.Findings, v1alpha1.ReasonControllerHandoffPending) {
			t.Fatal("not-collected Pods were reported as absent")
		}
	})
}

func TestStaleWorkloadConditionsDoNotDriveCurrentState(t *testing.T) {
	staleGeneration := int64(1)

	t.Run("quota reserved", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Workload.Generation = 2
		for index := range snapshot.Workload.Conditions {
			if snapshot.Workload.Conditions[index].Type == "QuotaReserved" {
				snapshot.Workload.Conditions[index].ObservedGeneration = &staleGeneration
			}
		}
		report := diagnoseSnapshot(t, snapshot)
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageQuotaReservation {
			t.Fatalf("primary = %#v", primary)
		}
		if got := stage(t, report, v1alpha1.StageControllerHandoff).State; got != v1alpha1.StageStateNotStarted {
			t.Fatalf("controller stage = %q", got)
		}
	})

	t.Run("admitted", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Workload.Generation = 2
		for index := range snapshot.Workload.Conditions {
			if snapshot.Workload.Conditions[index].Type == "Admitted" {
				snapshot.Workload.Conditions[index].ObservedGeneration = &staleGeneration
			}
		}
		report := diagnoseSnapshot(t, snapshot)
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageAdmissionChecks {
			t.Fatalf("primary = %#v", primary)
		}
	})

	t.Run("finished", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		snapshot.Workload.Generation = 2
		snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
			Type: "Finished", Status: "True", Reason: "Succeeded", ObservedGeneration: &staleGeneration,
		})
		report := diagnoseSnapshot(t, snapshot)
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonRunning {
			t.Fatalf("reason = %q", got)
		}
		if got := stage(t, report, v1alpha1.StageTerminal).Reason; got != v1alpha1.ReasonUnknown {
			t.Fatalf("terminal stage reason = %q", got)
		}
		if !strings.Contains(strings.Join(report.Limitations, "\n"), "different Workload generation") {
			t.Fatal("stale-condition limitation missing")
		}
	})
}

func TestCurrentPodWaitingOverridesAnotherRunningPod(t *testing.T) {
	snapshot := baseSnapshot(t)
	starting := snapshot.Pods[0]
	starting.Reference.Name = "starting"
	starting.Reference.UID = "starting-uid"
	starting.Phase = "Pending"
	starting.ContainerStatuses = []v1alpha1.ContainerStatus{{
		Name: "trainer", WaitingReason: "ContainerCreating",
	}}
	snapshot.Pods = append(snapshot.Pods, starting)
	report := diagnoseSnapshot(t, snapshot)
	primary := primaryFinding(t, report)
	if primary.Reason != v1alpha1.ReasonContainerStartPending || primary.State != v1alpha1.StageStateWaiting {
		t.Fatalf("primary = %#v", primary)
	}
	if !findingWithReason(report.Findings, v1alpha1.ReasonRunning) {
		t.Fatal("current Running Pod finding was not retained")
	}
}

func TestConflictingCurrentConditionsAreUnknown(t *testing.T) {
	t.Run("quota and admission", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		setWorkloadCondition(&snapshot, "QuotaReserved", "False", "WaitingForQuota")
		setWorkloadCondition(&snapshot, "Admitted", "True", "Admitted")
		report := diagnoseSnapshot(t, snapshot)
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageQuotaReservation {
			t.Fatalf("primary = %#v", primary)
		}
		if len(primary.EvidenceIDs) != 2 {
			t.Fatalf("conflict evidence = %#v", primary.EvidenceIDs)
		}
	})

	t.Run("job complete and failed", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		snapshot.Job.Conditions = []v1alpha1.Condition{
			{Type: "Complete", Status: "True", Reason: "CompletionsReached"},
			{Type: "Failed", Status: "True", Reason: "BackoffLimitExceeded"},
		}
		report := diagnoseSnapshot(t, snapshot)
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonUnknown || primary.Stage != v1alpha1.StageTerminal {
			t.Fatalf("primary = %#v", primary)
		}
		if len(primary.EvidenceIDs) != 2 {
			t.Fatalf("conflict evidence = %#v", primary.EvidenceIDs)
		}
	})
}

func diagnoseSnapshot(t *testing.T, snapshot v1alpha1.WorkloadSnapshot) v1alpha1.Diagnosis {
	t.Helper()
	report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
	if err != nil {
		t.Fatalf("Diagnose() error = %v", err)
	}
	return report
}

func findingWithReason(findings []v1alpha1.Finding, reason v1alpha1.ReasonCode) bool {
	for _, finding := range findings {
		if finding.Reason == reason {
			return true
		}
	}
	return false
}
