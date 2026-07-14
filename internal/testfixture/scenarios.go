// Package testfixture builds deterministic synthetic Job Doctor scenarios.
package testfixture

import (
	"fmt"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
)

const (
	// GoldenToolVersion keeps fixture output independent of the current build.
	GoldenToolVersion = "v0.1.0-fixture"
	fixtureTime       = "2026-07-13T08:00:00Z"
)

// Scenario is one checked-in synthetic acceptance case.
type Scenario struct {
	Name               string
	Summary            string
	Provenance         string
	ExpectedReason     v1alpha1.ReasonCode
	ExpectedStage      v1alpha1.LifecycleStage
	ExpectedOutcome    v1alpha1.Outcome
	ExpectedConfidence v1alpha1.Confidence
	Snapshot           v1alpha1.WorkloadSnapshot
}

type scenarioDefinition struct {
	name               string
	summary            string
	expectedReason     v1alpha1.ReasonCode
	expectedStage      v1alpha1.LifecycleStage
	expectedOutcome    v1alpha1.Outcome
	expectedConfidence v1alpha1.Confidence
	edit               func(*v1alpha1.WorkloadSnapshot)
}

// Scenarios returns the required v0.1 acceptance scenarios in stable order.
func Scenarios() ([]Scenario, error) {
	definitions := []scenarioDefinition{
		{
			name:               "localqueue-missing",
			summary:            "A suspended Job has a Workload whose referenced LocalQueue does not exist.",
			expectedReason:     v1alpha1.ReasonLocalQueueNotFound,
			expectedStage:      v1alpha1.StageQueueResolution,
			expectedOutcome:    v1alpha1.OutcomeBlocked,
			expectedConfidence: v1alpha1.ConfidenceObserved,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				stopBeforeAdmission(snapshot)
				snapshot.LocalQueue = nil
				snapshot.ClusterQueue = nil
				snapshot.ResourceFlavors = []v1alpha1.ResourceFlavor{}
				snapshot.Resolution.LocalQueueState = v1alpha1.ResolutionAbsent
				snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionNotCollected
				snapshot.Resolution.ResourceFlavorsState = v1alpha1.ResolutionNotCollected
				snapshot.Resolution.AdmissionChecksState = v1alpha1.ResolutionNotCollected
				setWorkloadCondition(snapshot, "QuotaReserved", "False", "PendingEvaluation", "The Workload has not entered a ClusterQueue.")
				setWorkloadCondition(snapshot, "Admitted", "False", "Pending", "The Workload is not admitted.")
			},
		},
		{
			name:               "waiting-for-quota",
			summary:            "The queue path is active, but the Workload has not reserved quota.",
			expectedReason:     v1alpha1.ReasonWaitingForQuota,
			expectedStage:      v1alpha1.StageQuotaReservation,
			expectedOutcome:    v1alpha1.OutcomeWaiting,
			expectedConfidence: v1alpha1.ConfidenceStructured,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				stopBeforeAdmission(snapshot)
				setWorkloadCondition(snapshot, "QuotaReserved", "False", "WaitingForQuota", "The Workload is waiting for available quota.")
				setWorkloadCondition(snapshot, "Admitted", "False", "Pending", "The Workload is not admitted.")
			},
		},
		{
			name:               "admission-check-rejected",
			summary:            "Quota is reserved, but a configured admission check rejected the Workload.",
			expectedReason:     v1alpha1.ReasonAdmissionCheckRejected,
			expectedStage:      v1alpha1.StageAdmissionChecks,
			expectedOutcome:    v1alpha1.OutcomeBlocked,
			expectedConfidence: v1alpha1.ConfidenceStructured,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				stopOwnedPods(snapshot)
				setWorkloadCondition(snapshot, "Admitted", "False", "AdmissionChecks", "An admission check rejected the Workload.")
				snapshot.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
					Name: "policy-check", State: "Rejected",
					Message:            "Synthetic policy rejection for fixture coverage.",
					LastTransitionTime: fixtureTime,
					PodSetNames:        []string{"main"},
				}}
				snapshot.ClusterQueue.AdmissionChecks = []string{"policy-check"}
				snapshot.AdmissionChecks = []v1alpha1.AdmissionCheck{{
					Reference: v1alpha1.ObjectReference{
						APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "AdmissionCheck", Name: "policy-check", UID: "check-uid",
					},
					ControllerName: "jobdoctor.dev/synthetic-policy",
					Conditions:     []v1alpha1.Condition{{Type: "Active", Status: "True", Reason: "Ready", LastTransitionTime: fixtureTime}},
				}}
				snapshot.Resolution.AdmissionChecksState = v1alpha1.ResolutionFound
			},
		},
		{
			name:               "pod-unschedulable",
			summary:            "The Workload is admitted and its Pod is blocked by insufficient synthetic GPU capacity.",
			expectedReason:     v1alpha1.ReasonInsufficientResources,
			expectedStage:      v1alpha1.StagePodScheduling,
			expectedOutcome:    v1alpha1.OutcomeBlocked,
			expectedConfidence: v1alpha1.ConfidenceMessageDerived,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Pods[0].Phase = "Pending"
				snapshot.Pods[0].PodScheduled = &v1alpha1.Condition{
					Type: "PodScheduled", Status: "False", Reason: "Unschedulable",
					Message: "The scheduler could not place the Pod.", LastTransitionTime: fixtureTime,
				}
				snapshot.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{Name: "trainer"}}
				snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(
					snapshot.Pods[0],
					"0/4 nodes are available: 4 Insufficient nvidia.com/gpu.",
				)}
				snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
			},
		},
		{
			name:               "image-pull-failure",
			summary:            "The admitted Pod is scheduled but its sanitized container status reports ImagePullBackOff.",
			expectedReason:     v1alpha1.ReasonImagePullFailed,
			expectedStage:      v1alpha1.StageContainerStartup,
			expectedOutcome:    v1alpha1.OutcomeBlocked,
			expectedConfidence: v1alpha1.ConfidenceObserved,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Pods[0].Phase = "Pending"
				snapshot.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{
					Name: "trainer", WaitingReason: "ImagePullBackOff",
					WaitingMessage: "redacted:sha256:0123456789abcdef",
				}}
			},
		},
		{
			name:               "completed-job",
			summary:            "The Job completed successfully after an older FailedScheduling Event.",
			expectedReason:     v1alpha1.ReasonSucceeded,
			expectedStage:      v1alpha1.StageTerminal,
			expectedOutcome:    v1alpha1.OutcomeSucceeded,
			expectedConfidence: v1alpha1.ConfidenceStructured,
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Job.Conditions = append(snapshot.Job.Conditions, v1alpha1.Condition{
					Type: "Complete", Status: "True", Reason: "CompletionsReached",
					Message: "The synthetic Job completed.", LastTransitionTime: fixtureTime,
				})
				snapshot.Job.Status.Succeeded = 1
				snapshot.Pods[0].Phase = "Succeeded"
				exitCode := int32(0)
				snapshot.Pods[0].ContainerStatuses = []v1alpha1.ContainerStatus{{
					Name: "trainer", TerminatedReason: "Completed", TerminatedExitCode: &exitCode,
				}}
				snapshot.Events = []v1alpha1.Event{failedSchedulingEvent(
					snapshot.Pods[0],
					"0/4 nodes are available: 4 Insufficient cpu.",
				)}
				snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
			},
		},
	}

	output := make([]Scenario, 0, len(definitions))
	for _, definition := range definitions {
		snapshot := baseSnapshot()
		definition.edit(&snapshot)
		sealed, err := snapshotio.Seal(snapshot)
		if err != nil {
			return nil, fmt.Errorf("seal scenario %s: %w", definition.name, err)
		}
		output = append(output, Scenario{
			Name:               definition.name,
			Summary:            definition.summary,
			Provenance:         "synthetic",
			ExpectedReason:     definition.expectedReason,
			ExpectedStage:      definition.expectedStage,
			ExpectedOutcome:    definition.expectedOutcome,
			ExpectedConfidence: definition.expectedConfidence,
			Snapshot:           sealed,
		})
	}
	return output, nil
}

func baseSnapshot() v1alpha1.WorkloadSnapshot {
	suspend := false
	observedGeneration := int64(1)
	jobReference := v1alpha1.ObjectReference{
		APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid",
	}
	workloadReference := v1alpha1.ObjectReference{
		APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload", Namespace: "research", Name: "train-42-workload", UID: "workload-uid",
	}
	podScheduling := v1alpha1.SchedulingSpec{
		SchedulerName: "default-scheduler",
		Containers: []v1alpha1.ContainerResources{{
			Name: "trainer", ImageDigest: "sha256:0123456789abcdef",
			Requests: []v1alpha1.NamedValue{{Name: "cpu", Value: "1"}, {Name: "nvidia.com/gpu", Value: "1"}},
			Limits:   []v1alpha1.NamedValue{{Name: "nvidia.com/gpu", Value: "1"}},
		}},
	}
	return v1alpha1.WorkloadSnapshot{
		APIVersion:              v1alpha1.APIVersion,
		Kind:                    v1alpha1.SnapshotKind,
		SchemaVersion:           v1alpha1.SchemaVersion,
		ToolVersion:             GoldenToolVersion,
		CollectionTime:          fixtureTime,
		SourceContext:           "context:sha256:0000000000000000",
		Subject:                 jobReference,
		KubernetesServerVersion: "v1.36.1",
		KueueAPIVersion:         "kueue.x-k8s.io/v1beta2",
		DigestAlgorithm:         v1alpha1.DigestAlgorithmSHA256,
		Resolution: v1alpha1.CollectionResolution{
			JobOwnerState:        v1alpha1.ResolutionFound,
			WorkloadState:        v1alpha1.ResolutionFound,
			WorkloadCandidates:   []v1alpha1.ObjectReference{},
			QueueName:            "research-queue",
			QueueNameSource:      v1alpha1.QueueNameSourceWorkload,
			LocalQueueState:      v1alpha1.ResolutionFound,
			ClusterQueueState:    v1alpha1.ResolutionFound,
			ResourceFlavorsState: v1alpha1.ResolutionFound,
			AdmissionChecksState: v1alpha1.ResolutionAbsent,
			PodsState:            v1alpha1.ResolutionFound,
			EventsState:          v1alpha1.ResolutionAbsent,
		},
		Job: &v1alpha1.Job{
			Reference: jobReference, CreationTime: "2026-07-13T07:55:00Z", Generation: 1,
			QueueNameLabel: "research-queue", Suspend: &suspend,
			Conditions:  []v1alpha1.Condition{},
			PodTemplate: podScheduling,
		},
		Workload: &v1alpha1.Workload{
			Reference: workloadReference, CreationTime: "2026-07-13T07:55:01Z", Generation: 1,
			QueueName: "research-queue",
			Owners: []v1alpha1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: "train-42", UID: "job-uid", Controller: true,
			}},
			PodSets: []v1alpha1.PodSetSummary{{Name: "main", Count: 1, Scheduling: podScheduling}},
			Conditions: []v1alpha1.Condition{
				{Type: "QuotaReserved", Status: "True", Reason: "QuotaReserved", LastTransitionTime: "2026-07-13T07:56:00Z", ObservedGeneration: &observedGeneration},
				{Type: "Admitted", Status: "True", Reason: "Admitted", LastTransitionTime: "2026-07-13T07:56:01Z", ObservedGeneration: &observedGeneration},
			},
			ClusterQueue: "shared-cluster-queue",
			Assignments: []v1alpha1.PodSetAssignment{{
				Name: "main",
				Flavors: []v1alpha1.FlavorAssignment{
					{Resource: "cpu", Flavor: "default-flavor"},
					{Resource: "nvidia.com/gpu", Flavor: "default-flavor"},
				},
				ResourceUsage: []v1alpha1.NamedValue{{Name: "cpu", Value: "1"}, {Name: "nvidia.com/gpu", Value: "1"}},
			}},
			AdmissionChecks: []v1alpha1.WorkloadAdmissionCheck{},
		},
		LocalQueue: &v1alpha1.LocalQueue{
			Reference: v1alpha1.ObjectReference{
				APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "LocalQueue", Namespace: "research", Name: "research-queue", UID: "localqueue-uid",
			},
			Generation:   1,
			ClusterQueue: "shared-cluster-queue",
			Conditions: []v1alpha1.Condition{{
				Type: "Active", Status: "True", Reason: "Ready", LastTransitionTime: "2026-07-13T07:54:00Z", ObservedGeneration: &observedGeneration,
			}},
			Reservations: []v1alpha1.NamedValue{{Name: "cpu", Value: "1"}, {Name: "nvidia.com/gpu", Value: "1"}},
		},
		ClusterQueue: &v1alpha1.ClusterQueue{
			Reference: v1alpha1.ObjectReference{
				APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ClusterQueue", Name: "shared-cluster-queue", UID: "clusterqueue-uid",
			},
			Generation: 1,
			Conditions: []v1alpha1.Condition{{
				Type: "Active", Status: "True", Reason: "Ready", LastTransitionTime: "2026-07-13T07:54:00Z", ObservedGeneration: &observedGeneration,
			}},
			AdmissionChecks: []string{},
			Quotas: []v1alpha1.FlavorQuota{{
				Flavor: "default-flavor",
				Resources: []v1alpha1.ResourceQuota{
					{Resource: "cpu", NominalQuota: "100"},
					{Resource: "nvidia.com/gpu", NominalQuota: "4"},
				},
			}},
		},
		ResourceFlavors: []v1alpha1.ResourceFlavor{{
			Reference: v1alpha1.ObjectReference{
				APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ResourceFlavor", Name: "default-flavor", UID: "flavor-uid",
			},
			NodeLabels: []v1alpha1.KeyValue{{Key: "node.kubernetes.io/instance-type", Value: "synthetic"}},
			NodeTaints: []v1alpha1.Taint{}, Tolerations: []v1alpha1.Toleration{},
		}},
		AdmissionChecks: []v1alpha1.AdmissionCheck{},
		Pods: []v1alpha1.Pod{{
			Reference: v1alpha1.ObjectReference{
				APIVersion: "v1", Kind: "Pod", Namespace: "research", Name: "train-42-main-abcde", UID: "pod-uid",
			},
			CreationTime: "2026-07-13T07:56:02Z",
			Owners: []v1alpha1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: "train-42", UID: "job-uid", Controller: true,
			}},
			Phase: "Running", PodScheduled: &v1alpha1.Condition{
				Type: "PodScheduled", Status: "True", Reason: "Scheduled", LastTransitionTime: "2026-07-13T07:56:03Z",
			},
			ContainerStatuses: []v1alpha1.ContainerStatus{{Name: "trainer", Ready: true}},
			Scheduling:        podScheduling,
		}},
		Events: []v1alpha1.Event{},
	}
}

func stopBeforeAdmission(snapshot *v1alpha1.WorkloadSnapshot) {
	stopOwnedPods(snapshot)
	snapshot.Workload.ClusterQueue = ""
	snapshot.Workload.Assignments = []v1alpha1.PodSetAssignment{}
}

func stopOwnedPods(snapshot *v1alpha1.WorkloadSnapshot) {
	suspended := true
	snapshot.Job.Suspend = &suspended
	snapshot.Pods = []v1alpha1.Pod{}
	snapshot.Events = []v1alpha1.Event{}
	snapshot.Resolution.PodsState = v1alpha1.ResolutionAbsent
	snapshot.Resolution.EventsState = v1alpha1.ResolutionAbsent
}

func setWorkloadCondition(
	snapshot *v1alpha1.WorkloadSnapshot,
	conditionType, status, reason, message string,
) {
	for index := range snapshot.Workload.Conditions {
		if snapshot.Workload.Conditions[index].Type != conditionType {
			continue
		}
		snapshot.Workload.Conditions[index].Status = status
		snapshot.Workload.Conditions[index].Reason = reason
		snapshot.Workload.Conditions[index].Message = message
		return
	}
}

func failedSchedulingEvent(pod v1alpha1.Pod, message string) v1alpha1.Event {
	return v1alpha1.Event{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "v1", Kind: "Event", Namespace: pod.Reference.Namespace,
			Name: "train-42-failed-scheduling.18f0000000000000", UID: "event-uid",
		},
		InvolvedObject:      pod.Reference,
		Type:                "Warning",
		Reason:              "FailedScheduling",
		Message:             message,
		Count:               1,
		ObservedTime:        "2026-07-13T07:56:04Z",
		ReportingController: "default-scheduler",
	}
}
