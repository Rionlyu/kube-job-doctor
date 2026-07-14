package diagnose

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
)

func TestMandatoryScenarios(t *testing.T) {
	tests := []struct {
		name           string
		edit           func(*v1alpha1.WorkloadSnapshot)
		wantReason     v1alpha1.ReasonCode
		wantStage      v1alpha1.LifecycleStage
		wantOutcome    v1alpha1.Outcome
		wantConfidence v1alpha1.Confidence
	}{
		{
			name: "missing LocalQueue",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				stopPods(s)
				s.LocalQueue = nil
				s.ClusterQueue = nil
				s.Resolution.LocalQueueState = v1alpha1.ResolutionAbsent
				s.Resolution.ClusterQueueState = v1alpha1.ResolutionNotCollected
			},
			wantReason:     v1alpha1.ReasonLocalQueueNotFound,
			wantStage:      v1alpha1.StageQueueResolution,
			wantOutcome:    v1alpha1.OutcomeBlocked,
			wantConfidence: v1alpha1.ConfidenceObserved,
		},
		{
			name: "waiting for quota",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				stopPods(s)
				setWorkloadCondition(s, "QuotaReserved", "False", "WaitingForQuota")
				setWorkloadCondition(s, "Admitted", "False", "Pending")
			},
			wantReason:     v1alpha1.ReasonWaitingForQuota,
			wantStage:      v1alpha1.StageQuotaReservation,
			wantOutcome:    v1alpha1.OutcomeWaiting,
			wantConfidence: v1alpha1.ConfidenceStructured,
		},
		{
			name: "admission rejected",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				stopPods(s)
				setWorkloadCondition(s, "Admitted", "False", "AdmissionChecks")
				s.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
					Name: "check-a", State: "Rejected", PodSetNames: []string{},
				}}
			},
			wantReason:     v1alpha1.ReasonAdmissionCheckRejected,
			wantStage:      v1alpha1.StageAdmissionChecks,
			wantOutcome:    v1alpha1.OutcomeBlocked,
			wantConfidence: v1alpha1.ConfidenceStructured,
		},
		{
			name: "admitted Pod unschedulable",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				s.Pods[0].Phase = "Pending"
				s.Pods[0].PodScheduled = &v1alpha1.Condition{
					Type: "PodScheduled", Status: "False", Reason: "Unschedulable",
				}
				s.Events = []v1alpha1.Event{failedSchedulingEvent(
					s.Pods[0],
					"0/4 nodes are available: 4 Insufficient nvidia.com/gpu.",
				)}
				s.Resolution.EventsState = v1alpha1.ResolutionFound
			},
			wantReason:     v1alpha1.ReasonInsufficientResources,
			wantStage:      v1alpha1.StagePodScheduling,
			wantOutcome:    v1alpha1.OutcomeBlocked,
			wantConfidence: v1alpha1.ConfidenceMessageDerived,
		},
		{
			name: "image pull",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				s.Pods[0].Phase = "Pending"
				s.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{
					Name: "trainer", WaitingReason: "ImagePullBackOff",
				}}
			},
			wantReason:     v1alpha1.ReasonImagePullFailed,
			wantStage:      v1alpha1.StageContainerStartup,
			wantOutcome:    v1alpha1.OutcomeBlocked,
			wantConfidence: v1alpha1.ConfidenceObserved,
		},
		{
			name: "completed overrides stale Event",
			edit: func(s *v1alpha1.WorkloadSnapshot) {
				s.Job.Conditions = append(s.Job.Conditions, v1alpha1.Condition{
					Type: "Complete", Status: "True", Reason: "CompletionsReached",
				})
				s.Pods[0].Phase = "Succeeded"
				s.Events = []v1alpha1.Event{failedSchedulingEvent(
					s.Pods[0],
					"0/4 nodes are available: 4 Insufficient cpu.",
				)}
				s.Resolution.EventsState = v1alpha1.ResolutionFound
			},
			wantReason:     v1alpha1.ReasonSucceeded,
			wantStage:      v1alpha1.StageTerminal,
			wantOutcome:    v1alpha1.OutcomeSucceeded,
			wantConfidence: v1alpha1.ConfidenceStructured,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			test.edit(&snapshot)
			snapshot = reseal(t, snapshot)
			report, err := Diagnose(context.Background(), snapshot, Options{
				Source: v1alpha1.DiagnosisSourceSnapshot, ToolVersion: "v0.1.0-dev",
			})
			if err != nil {
				t.Fatalf("Diagnose() error = %v", err)
			}
			primary := primaryFinding(t, report)
			if primary.Reason != test.wantReason || primary.Stage != test.wantStage ||
				report.Outcome != test.wantOutcome || primary.Confidence != test.wantConfidence {
				t.Fatalf("primary = %#v, outcome=%q", primary, report.Outcome)
			}
		})
	}
}

func TestQuotaReasonMappings(t *testing.T) {
	tests := []struct {
		raw    string
		reason v1alpha1.ReasonCode
		state  v1alpha1.StageState
	}{
		{"WaitingForQuota", v1alpha1.ReasonWaitingForQuota, v1alpha1.StageStateWaiting},
		{"ExceedsMaxQuota", v1alpha1.ReasonExceedsMaxQuota, v1alpha1.StageStateBlocked},
		{"NoMatchingFlavor", v1alpha1.ReasonNoMatchingFlavor, v1alpha1.StageStateBlocked},
		{"TopologyPlacementFailed", v1alpha1.ReasonTopologyPlacementFailed, v1alpha1.StageStateBlocked},
		{"WaitingForPreemptedWorkloads", v1alpha1.ReasonWaitingForPreemptedWorkloads, v1alpha1.StageStateWaiting},
		{"PendingEvaluation", v1alpha1.ReasonPendingEvaluation, v1alpha1.StageStateWaiting},
		{"WaitingForPodsReady", v1alpha1.ReasonWaitingForPodsReady, v1alpha1.StageStateWaiting},
		{"Misconfigured", v1alpha1.ReasonQuotaMisconfigured, v1alpha1.StageStateBlocked},
		{"Suspended", v1alpha1.ReasonWorkloadSuspended, v1alpha1.StageStateBlocked},
		{"FutureReason", v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown},
	}
	for _, test := range tests {
		t.Run(test.raw, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			stopPods(&snapshot)
			setWorkloadCondition(&snapshot, "QuotaReserved", "False", test.raw)
			setWorkloadCondition(&snapshot, "Admitted", "False", "Pending")
			report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
			if err != nil {
				t.Fatal(err)
			}
			primary := primaryFinding(t, report)
			if primary.Reason != test.reason || primary.State != test.state {
				t.Fatalf("primary = %#v", primary)
			}
			if test.reason == v1alpha1.ReasonUnknown && primary.Confidence != v1alpha1.ConfidenceUnknown {
				t.Fatalf("unknown reason confidence = %q", primary.Confidence)
			}
		})
	}
}

func TestAdmissionCheckStates(t *testing.T) {
	tests := []struct {
		state      string
		reason     v1alpha1.ReasonCode
		stageState v1alpha1.StageState
	}{
		{"Rejected", v1alpha1.ReasonAdmissionCheckRejected, v1alpha1.StageStateBlocked},
		{"Retry", v1alpha1.ReasonAdmissionCheckRetrying, v1alpha1.StageStateWaiting},
		{"Pending", v1alpha1.ReasonAdmissionChecksPending, v1alpha1.StageStateWaiting},
		{"Future", v1alpha1.ReasonUnknown, v1alpha1.StageStateUnknown},
	}
	for _, test := range tests {
		t.Run(test.state, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			stopPods(&snapshot)
			setWorkloadCondition(&snapshot, "Admitted", "False", "AdmissionChecks")
			snapshot.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
				Name: "check-a", State: test.state, PodSetNames: []string{},
			}}
			report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
			if err != nil {
				t.Fatal(err)
			}
			primary := primaryFinding(t, report)
			if primary.Reason != test.reason || primary.State != test.stageState {
				t.Fatalf("primary = %#v", primary)
			}
		})
	}
}

func TestControllerAndPodHandoff(t *testing.T) {
	t.Run("admitted but suspended", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		value := true
		snapshot.Job.Suspend = &value
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonControllerHandoffPending {
			t.Fatalf("reason = %q", got)
		}
	})
	t.Run("unsuspended without Pods", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonControllerHandoffPending ||
			primary.Stage != v1alpha1.StagePodScheduling ||
			primary.State != v1alpha1.StageStateWaiting {
			t.Fatalf("primary = %#v", primary)
		}
	})
	t.Run("nil suspend has default false semantics", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		snapshot.Job.Suspend = nil
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := stage(t, report, v1alpha1.StageControllerHandoff); got.Reason != v1alpha1.ReasonJobUnsuspended {
			t.Fatalf("handoff = %#v", got)
		}
	})
	t.Run("custom managedBy is unsupported", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		managedBy := "example.com/job-controller"
		snapshot.Job.ManagedBy = &managedBy
		snapshot.Job.Suspend = nil
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		handoff := stage(t, report, v1alpha1.StageControllerHandoff)
		if handoff.State != v1alpha1.StageStateUnknown || handoff.Reason != v1alpha1.ReasonUnknown {
			t.Fatalf("handoff = %#v", handoff)
		}
		if got := stage(t, report, v1alpha1.StagePodScheduling).State; got != v1alpha1.StageStateNotStarted {
			t.Fatalf("pod scheduling state = %q, want not-started", got)
		}
		if findingWithReason(report.Findings, v1alpha1.ReasonJobUnsuspended) {
			t.Fatal("custom controller was reported as completed handoff")
		}
	})
	t.Run("explicit built-in managedBy is supported", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		stopPods(&snapshot)
		managedBy := builtInJobController
		snapshot.Job.ManagedBy = &managedBy
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := stage(t, report, v1alpha1.StageControllerHandoff); got.Reason != v1alpha1.ReasonJobUnsuspended {
			t.Fatalf("handoff = %#v", got)
		}
	})
	t.Run("custom managedBy does not hide observed Pod blockers", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		managedBy := "example.com/job-controller"
		snapshot.Job.ManagedBy = &managedBy
		snapshot.Pods[0].Phase = "Pending"
		snapshot.Pods[0].PodScheduled = &v1alpha1.Condition{
			Type: "PodScheduled", Status: "False", Reason: "Unschedulable",
		}
		snapshot.Events = []v1alpha1.Event{
			failedSchedulingEvent(snapshot.Pods[0], "0/1 nodes are available: 1 Insufficient cpu."),
		}
		snapshot.Resolution.EventsState = v1alpha1.ResolutionFound

		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := stage(t, report, v1alpha1.StageControllerHandoff); got.State != v1alpha1.StageStateUnknown {
			t.Fatalf("handoff = %#v", got)
		}
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonInsufficientResources {
			t.Fatalf("primary reason = %q, want %q", got, v1alpha1.ReasonInsufficientResources)
		}
	})
}

func TestObservedDefaultQueueCarriesTemporalLimitation(t *testing.T) {
	snapshot := baseSnapshot(t)
	snapshot.Resolution.QueueName = "default"
	snapshot.Resolution.QueueNameSource = v1alpha1.QueueNameSourceDefault
	snapshot.LocalQueue.Reference.Name = "default"
	report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(report.Limitations, "\n"), "does not prove that admission defaulting applied") {
		t.Fatalf("limitations = %#v", report.Limitations)
	}
}

func TestContainerReasons(t *testing.T) {
	tests := []struct {
		waiting string
		reason  v1alpha1.ReasonCode
		state   v1alpha1.StageState
	}{
		{"ErrImagePull", v1alpha1.ReasonImagePullFailed, v1alpha1.StageStateBlocked},
		{"ImagePullBackOff", v1alpha1.ReasonImagePullFailed, v1alpha1.StageStateBlocked},
		{"InvalidImageName", v1alpha1.ReasonImagePullFailed, v1alpha1.StageStateBlocked},
		{"CreateContainerConfigError", v1alpha1.ReasonContainerStartFailed, v1alpha1.StageStateBlocked},
		{"CreateContainerError", v1alpha1.ReasonContainerStartFailed, v1alpha1.StageStateBlocked},
		{"CrashLoopBackOff", v1alpha1.ReasonContainerStartFailed, v1alpha1.StageStateBlocked},
		{"ContainerCreating", v1alpha1.ReasonContainerStartPending, v1alpha1.StageStateWaiting},
	}
	for _, test := range tests {
		t.Run(test.waiting, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			snapshot.Pods[0].Phase = "Pending"
			snapshot.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{
				Name: "trainer", WaitingReason: test.waiting,
			}}
			report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
			if err != nil {
				t.Fatal(err)
			}
			primary := primaryFinding(t, report)
			if primary.Reason != test.reason || primary.State != test.state {
				t.Fatalf("primary = %#v", primary)
			}
		})
	}
}

func TestRunningAndTerminalPrecedence(t *testing.T) {
	t.Run("running suppresses stale scheduling Event", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(
			snapshot.Pods[0], "0/1 nodes are available: 1 Insufficient cpu.",
		)}
		snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonRunning {
			t.Fatalf("reason = %q", got)
		}
	})
	t.Run("failed terminal wins", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		snapshot.Job.Conditions = append(snapshot.Job.Conditions, v1alpha1.Condition{
			Type: "Failed", Status: "True", Reason: "BackoffLimitExceeded",
		})
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		primary := primaryFinding(t, report)
		if primary.Reason != v1alpha1.ReasonFailed || report.Outcome != v1alpha1.OutcomeFailed {
			t.Fatalf("primary = %#v, outcome=%q", primary, report.Outcome)
		}
	})
	t.Run("mixed running and currently unschedulable Pods", func(t *testing.T) {
		snapshot := baseSnapshot(t)
		blocked := snapshot.Pods[0]
		blocked.Reference.Name = "blocked"
		blocked.Reference.UID = "blocked-uid"
		blocked.Phase = "Pending"
		blocked.PodScheduled = &v1alpha1.Condition{Type: "PodScheduled", Status: "False", Reason: "Unschedulable"}
		snapshot.Pods = append(snapshot.Pods, blocked)
		report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
		if err != nil {
			t.Fatal(err)
		}
		if got := primaryFinding(t, report).Reason; got != v1alpha1.ReasonPodUnschedulable {
			t.Fatalf("reason = %q", got)
		}
	})
}

func TestEvictedAndPreemptedFindings(t *testing.T) {
	for _, conditionType := range []string{"Evicted", "Preempted"} {
		t.Run(conditionType, func(t *testing.T) {
			snapshot := baseSnapshot(t)
			stopPods(&snapshot)
			setWorkloadCondition(&snapshot, "QuotaReserved", "False", "WaitingForQuota")
			setWorkloadCondition(&snapshot, "Admitted", "False", "Pending")
			snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
				Type: conditionType, Status: "True", Reason: "InClusterQueue",
			})
			report, err := Diagnose(context.Background(), reseal(t, snapshot), Options{})
			if err != nil {
				t.Fatal(err)
			}
			want := v1alpha1.ReasonWorkloadEvicted
			if conditionType == "Preempted" {
				want = v1alpha1.ReasonWorkloadPreempted
			}
			found := false
			for _, finding := range report.Findings {
				if finding.Reason == want {
					found = true
				}
			}
			if !found {
				t.Fatalf("missing %q finding: %#v", want, report.Findings)
			}
		})
	}
}

func TestDeterminismImmutabilityAndCancellation(t *testing.T) {
	snapshot := baseSnapshot(t)
	before := cloneSnapshot(t, snapshot)
	first, err := Diagnose(context.Background(), snapshot, Options{})
	if err != nil {
		t.Fatal(err)
	}
	second, err := Diagnose(context.Background(), snapshot, Options{})
	if err != nil {
		t.Fatal(err)
	}
	firstJSON, _ := json.Marshal(first)
	secondJSON, _ := json.Marshal(second)
	if string(firstJSON) != string(secondJSON) {
		t.Fatal("repeated diagnosis differs")
	}
	if !reflect.DeepEqual(snapshot, before) {
		t.Fatal("Diagnose() mutated its input")
	}
	if len(first.Stages) != len(v1alpha1.LifecycleStages()) {
		t.Fatalf("stage count = %d", len(first.Stages))
	}
	for i, expected := range v1alpha1.LifecycleStages() {
		if first.Stages[i].Stage != expected {
			t.Fatalf("stage[%d] = %q, want %q", i, first.Stages[i].Stage, expected)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Diagnose(ctx, snapshot, Options{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled Diagnose() error = %v", err)
	}
}

func baseSnapshot(t *testing.T) v1alpha1.WorkloadSnapshot {
	t.Helper()
	return baseSnapshotTB(t)
}

func baseSnapshotTB(t testing.TB) v1alpha1.WorkloadSnapshot {
	t.Helper()
	suspend := false
	snapshot := v1alpha1.WorkloadSnapshot{
		APIVersion:      v1alpha1.APIVersion,
		Kind:            v1alpha1.SnapshotKind,
		SchemaVersion:   v1alpha1.SchemaVersion,
		ToolVersion:     "v0.1.0-dev",
		CollectionTime:  "2026-07-13T08:00:00Z",
		Subject:         v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid"},
		KueueAPIVersion: "kueue.x-k8s.io/v1beta2",
		DigestAlgorithm: v1alpha1.DigestAlgorithmSHA256,
		Resolution: v1alpha1.CollectionResolution{
			JobOwnerState:        v1alpha1.ResolutionFound,
			WorkloadState:        v1alpha1.ResolutionFound,
			WorkloadCandidates:   []v1alpha1.ObjectReference{},
			QueueName:            "queue-a",
			QueueNameSource:      v1alpha1.QueueNameSourceWorkload,
			LocalQueueState:      v1alpha1.ResolutionFound,
			ClusterQueueState:    v1alpha1.ResolutionFound,
			ResourceFlavorsState: v1alpha1.ResolutionAbsent,
			AdmissionChecksState: v1alpha1.ResolutionAbsent,
			PodsState:            v1alpha1.ResolutionFound,
			EventsState:          v1alpha1.ResolutionAbsent,
		},
		Job: &v1alpha1.Job{
			Reference:  v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid"},
			Generation: 1, Suspend: &suspend,
		},
		Workload: &v1alpha1.Workload{
			Reference:  v1alpha1.ObjectReference{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload", Namespace: "research", Name: "train-42-workload", UID: "workload-uid"},
			Generation: 1, QueueName: "queue-a",
			Owners:  []v1alpha1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: "train-42", UID: "job-uid", Controller: true}},
			PodSets: []v1alpha1.PodSetSummary{},
			Conditions: []v1alpha1.Condition{
				{Type: "QuotaReserved", Status: "True", Reason: "QuotaReserved"},
				{Type: "Admitted", Status: "True", Reason: "Admitted"},
			},
			Assignments:     []v1alpha1.PodSetAssignment{},
			AdmissionChecks: []v1alpha1.WorkloadAdmissionCheck{},
		},
		LocalQueue: &v1alpha1.LocalQueue{
			Reference:    v1alpha1.ObjectReference{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "LocalQueue", Namespace: "research", Name: "queue-a", UID: "lq-uid"},
			Generation:   1,
			ClusterQueue: "cluster-a",
			Conditions:   []v1alpha1.Condition{{Type: "Active", Status: "True", Reason: "Ready"}},
			Reservations: []v1alpha1.NamedValue{},
		},
		ClusterQueue: &v1alpha1.ClusterQueue{
			Reference:       v1alpha1.ObjectReference{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ClusterQueue", Name: "cluster-a", UID: "cq-uid"},
			Generation:      1,
			Conditions:      []v1alpha1.Condition{{Type: "Active", Status: "True", Reason: "Ready"}},
			AdmissionChecks: []string{}, Quotas: []v1alpha1.FlavorQuota{},
		},
		ResourceFlavors: []v1alpha1.ResourceFlavor{},
		AdmissionChecks: []v1alpha1.AdmissionCheck{},
		Pods: []v1alpha1.Pod{{
			Reference:         v1alpha1.ObjectReference{APIVersion: "v1", Kind: "Pod", Namespace: "research", Name: "train-42-pod", UID: "pod-uid"},
			Owners:            []v1alpha1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: "train-42", UID: "job-uid", Controller: true}},
			Phase:             "Running",
			PodScheduled:      &v1alpha1.Condition{Type: "PodScheduled", Status: "True"},
			ContainerStatuses: []v1alpha1.ContainerStatus{{Name: "trainer", Ready: true}},
		}},
		Events: []v1alpha1.Event{},
	}
	return resealTB(t, snapshot)
}

func reseal(t *testing.T, snapshot v1alpha1.WorkloadSnapshot) v1alpha1.WorkloadSnapshot {
	t.Helper()
	return resealTB(t, snapshot)
}

func resealTB(t testing.TB, snapshot v1alpha1.WorkloadSnapshot) v1alpha1.WorkloadSnapshot {
	t.Helper()
	snapshot.Digest = ""
	sealed, err := snapshotio.Seal(snapshot)
	if err != nil {
		t.Fatalf("Seal(): %v", err)
	}
	return sealed
}

func cloneSnapshot(t *testing.T, snapshot v1alpha1.WorkloadSnapshot) v1alpha1.WorkloadSnapshot {
	t.Helper()
	data, err := json.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	var out v1alpha1.WorkloadSnapshot
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

func stopPods(snapshot *v1alpha1.WorkloadSnapshot) {
	snapshot.Pods = []v1alpha1.Pod{}
	snapshot.Events = []v1alpha1.Event{}
	snapshot.Resolution.PodsState = v1alpha1.ResolutionAbsent
	snapshot.Resolution.EventsState = v1alpha1.ResolutionAbsent
}

func setWorkloadCondition(snapshot *v1alpha1.WorkloadSnapshot, conditionType, status, reason string) {
	for i := range snapshot.Workload.Conditions {
		if snapshot.Workload.Conditions[i].Type == conditionType {
			snapshot.Workload.Conditions[i].Status = status
			snapshot.Workload.Conditions[i].Reason = reason
			return
		}
	}
	snapshot.Workload.Conditions = append(snapshot.Workload.Conditions, v1alpha1.Condition{
		Type: conditionType, Status: status, Reason: reason,
	})
}

func failedSchedulingEvent(pod v1alpha1.Pod, message string) v1alpha1.Event {
	return v1alpha1.Event{
		Reference:      v1alpha1.ObjectReference{APIVersion: "v1", Kind: "Event", Namespace: pod.Reference.Namespace, Name: "failed-scheduling", UID: "event-uid"},
		InvolvedObject: pod.Reference,
		Type:           "Warning", Reason: "FailedScheduling", Message: message, Count: 1,
		ObservedTime: "2026-07-13T07:59:00Z", ReportingController: "default-scheduler",
	}
}

func primaryFinding(t *testing.T, report v1alpha1.Diagnosis) v1alpha1.Finding {
	t.Helper()
	for _, finding := range report.Findings {
		if finding.ID == report.PrimaryFindingID {
			return finding
		}
	}
	t.Fatalf("primary finding %q missing", report.PrimaryFindingID)
	return v1alpha1.Finding{}
}

func stage(t *testing.T, report v1alpha1.Diagnosis, wanted v1alpha1.LifecycleStage) v1alpha1.StageAssessment {
	t.Helper()
	for _, item := range report.Stages {
		if item.Stage == wanted {
			return item
		}
	}
	t.Fatalf("stage %q missing", wanted)
	return v1alpha1.StageAssessment{}
}
