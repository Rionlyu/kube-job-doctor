package messageparse

import (
	"strings"

	v1alpha1 "github.com/Rionlyu/queueflight/api/v1alpha1"
)

// ParseKueueQuota classifies a deliberately small allowlist of scheduler
// messages emitted by the frozen Kueue v0.18.3 baseline when a
// QuotaReserved=False condition has reason Pending. Successful results are
// version-sensitive and must be reported as message-derived.
func ParseKueueQuota(message string) Result {
	lower := strings.ToLower(message)
	switch {
	case strings.Contains(lower, "pending the preemption of"):
		return Result{Matched: true, Reason: v1alpha1.ReasonWaitingForPreemptedWorkloads, Attributes: []v1alpha1.NamedValue{}}
	case strings.Contains(lower, "> maximum capacity"):
		return Result{
			Matched:    true,
			Reason:     v1alpha1.ReasonExceedsMaxQuota,
			Attributes: quotaResourceAttribute(message, lower, "insufficient quota for "),
		}
	case strings.Contains(lower, "does not contain the requested level") ||
		strings.Contains(lower, "topology ") &&
			(strings.Contains(lower, "doesn't allow to fit") || strings.Contains(lower, "allows to fit only")):
		return Result{Matched: true, Reason: v1alpha1.ReasonTopologyPlacementFailed, Attributes: []v1alpha1.NamedValue{}}
	case strings.Contains(lower, "flavor ") &&
		(strings.Contains(lower, " not found") || strings.Contains(lower, "doesn't match node affinity")):
		return Result{Matched: true, Reason: v1alpha1.ReasonNoMatchingFlavor, Attributes: []v1alpha1.NamedValue{}}
	case strings.Contains(lower, "resource ") && strings.Contains(lower, " unavailable in clusterqueue"):
		return Result{Matched: true, Reason: v1alpha1.ReasonNoMatchingFlavor, Attributes: []v1alpha1.NamedValue{}}
	case strings.Contains(lower, "insufficient unused quota for "):
		return Result{
			Matched:    true,
			Reason:     v1alpha1.ReasonWaitingForQuota,
			Attributes: quotaResourceAttribute(message, lower, "insufficient unused quota for "),
		}
	default:
		return Result{Matched: false, Reason: v1alpha1.ReasonUnknown, Attributes: []v1alpha1.NamedValue{}}
	}
}

func quotaResourceAttribute(message, lower, prefix string) []v1alpha1.NamedValue {
	index := strings.Index(lower, prefix)
	if index < 0 {
		return []v1alpha1.NamedValue{}
	}
	resource := scanResourceName(message[index+len(prefix):])
	if resource == "" {
		return []v1alpha1.NamedValue{}
	}
	return []v1alpha1.NamedValue{{Name: "resource", Value: resource}}
}
