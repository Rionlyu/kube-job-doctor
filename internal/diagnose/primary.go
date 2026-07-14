package diagnose

import (
	"cmp"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func selectPrimary(findings []v1alpha1.Finding) (v1alpha1.Finding, error) {
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.Reason == v1alpha1.ReasonFailed || finding.Reason == v1alpha1.ReasonSucceeded
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.Stage == v1alpha1.StageTerminal && finding.Reason == v1alpha1.ReasonUnknown
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.Reason == v1alpha1.ReasonWorkloadPreempted ||
			finding.Reason == v1alpha1.ReasonWorkloadEvicted
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.State == v1alpha1.StageStateBlocked
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.State == v1alpha1.StageStateWaiting
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.Reason == v1alpha1.ReasonRunning
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.Reason == v1alpha1.ReasonUnknown
	}); ok {
		return finding, nil
	}
	if finding, ok := bestMatching(findings, func(finding v1alpha1.Finding) bool {
		return finding.State == v1alpha1.StageStateActive
	}); ok {
		return finding, nil
	}
	return v1alpha1.Finding{}, errNoPrimary
}

func bestMatching(
	findings []v1alpha1.Finding,
	matches func(v1alpha1.Finding) bool,
) (v1alpha1.Finding, bool) {
	var best v1alpha1.Finding
	ok := false
	for _, finding := range findings {
		if !matches(finding) {
			continue
		}
		if !ok || compareFinding(finding, best) < 0 {
			best = finding
			ok = true
		}
	}
	return best, ok
}

func compareFinding(a, b v1alpha1.Finding) int {
	return cmp.Or(
		cmp.Compare(stageRank(a.Stage), stageRank(b.Stage)),
		cmp.Compare(reasonRank(a.Reason), reasonRank(b.Reason)),
		cmp.Compare(a.ID, b.ID),
	)
}

func stageRank(stage v1alpha1.LifecycleStage) int {
	for index, candidate := range v1alpha1.LifecycleStages() {
		if stage == candidate {
			return index
		}
	}
	return len(v1alpha1.LifecycleStages())
}

func reasonRank(reason v1alpha1.ReasonCode) int {
	order := []v1alpha1.ReasonCode{
		v1alpha1.ReasonFailed,
		v1alpha1.ReasonSucceeded,
		v1alpha1.ReasonMultipleWorkloadsFound,
		v1alpha1.ReasonQueueNameMissing,
		v1alpha1.ReasonLocalQueueNotFound,
		v1alpha1.ReasonLocalQueueInactive,
		v1alpha1.ReasonClusterQueueNotFound,
		v1alpha1.ReasonClusterQueueInactive,
		v1alpha1.ReasonExceedsMaxQuota,
		v1alpha1.ReasonNoMatchingFlavor,
		v1alpha1.ReasonTopologyPlacementFailed,
		v1alpha1.ReasonQuotaMisconfigured,
		v1alpha1.ReasonWorkloadSuspended,
		v1alpha1.ReasonWorkloadPreempted,
		v1alpha1.ReasonWorkloadEvicted,
		v1alpha1.ReasonAdmissionCheckRejected,
		v1alpha1.ReasonControllerHandoffPending,
		v1alpha1.ReasonInsufficientResources,
		v1alpha1.ReasonUntoleratedTaint,
		v1alpha1.ReasonNodeAffinityMismatch,
		v1alpha1.ReasonTopologySpreadUnsatisfied,
		v1alpha1.ReasonVolumeBindingFailed,
		v1alpha1.ReasonPodUnschedulable,
		v1alpha1.ReasonImagePullFailed,
		v1alpha1.ReasonContainerStartFailed,
		v1alpha1.ReasonWaitingForQuota,
		v1alpha1.ReasonWaitingForPreemptedWorkloads,
		v1alpha1.ReasonPendingEvaluation,
		v1alpha1.ReasonWaitingForPodsReady,
		v1alpha1.ReasonAdmissionCheckRetrying,
		v1alpha1.ReasonAdmissionChecksPending,
		v1alpha1.ReasonQuotaReservedNotAdmitted,
		v1alpha1.ReasonWorkloadNotCreated,
		v1alpha1.ReasonContainerStartPending,
		v1alpha1.ReasonRunning,
		v1alpha1.ReasonUnknown,
	}
	for index, candidate := range order {
		if reason == candidate {
			return index
		}
	}
	return len(order)
}
