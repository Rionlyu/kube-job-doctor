package snapshot

import (
	"cmp"
	"slices"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// Normalize canonicalizes ordering, empty arrays, and timestamps in place.
// Callers that must preserve input should pass a copy or use Seal.
func Normalize(s *v1alpha1.WorkloadSnapshot) {
	s.CollectionTime = normalizeTime(s.CollectionTime)
	s.Resolution.WorkloadCandidates = ensure(s.Resolution.WorkloadCandidates)
	slices.SortFunc(s.Resolution.WorkloadCandidates, compareReference)
	s.ResourceFlavors = ensure(s.ResourceFlavors)
	s.AdmissionChecks = ensure(s.AdmissionChecks)
	s.Pods = ensure(s.Pods)
	s.Events = ensure(s.Events)

	if s.Job != nil {
		normalizeJob(s.Job)
	}
	if s.Workload != nil {
		normalizeWorkload(s.Workload)
	}
	if s.LocalQueue != nil {
		s.LocalQueue.Conditions = normalizeConditions(s.LocalQueue.Conditions)
		s.LocalQueue.Reservations = normalizeNamedValues(s.LocalQueue.Reservations)
	}
	if s.ClusterQueue != nil {
		s.ClusterQueue.Conditions = normalizeConditions(s.ClusterQueue.Conditions)
		s.ClusterQueue.AdmissionChecks = ensure(s.ClusterQueue.AdmissionChecks)
		slices.Sort(s.ClusterQueue.AdmissionChecks)
		s.ClusterQueue.Quotas = ensure(s.ClusterQueue.Quotas)
		for i := range s.ClusterQueue.Quotas {
			s.ClusterQueue.Quotas[i].Resources = ensure(s.ClusterQueue.Quotas[i].Resources)
			slices.SortFunc(s.ClusterQueue.Quotas[i].Resources, func(a, b v1alpha1.ResourceQuota) int {
				return cmp.Or(
					cmp.Compare(a.Resource, b.Resource),
					cmp.Compare(a.NominalQuota, b.NominalQuota),
					cmp.Compare(a.BorrowingLimit, b.BorrowingLimit),
					cmp.Compare(a.LendingLimit, b.LendingLimit),
				)
			})
		}
		slices.SortFunc(s.ClusterQueue.Quotas, func(a, b v1alpha1.FlavorQuota) int {
			return cmp.Compare(a.Flavor, b.Flavor)
		})
	}

	for i := range s.ResourceFlavors {
		flavor := &s.ResourceFlavors[i]
		flavor.NodeLabels = ensure(flavor.NodeLabels)
		slices.SortFunc(flavor.NodeLabels, compareKeyValue)
		flavor.NodeTaints = ensure(flavor.NodeTaints)
		slices.SortFunc(flavor.NodeTaints, compareTaint)
		flavor.Tolerations = ensure(flavor.Tolerations)
		slices.SortFunc(flavor.Tolerations, compareToleration)
	}
	slices.SortFunc(s.ResourceFlavors, func(a, b v1alpha1.ResourceFlavor) int {
		return compareReference(a.Reference, b.Reference)
	})

	for i := range s.AdmissionChecks {
		s.AdmissionChecks[i].Conditions = normalizeConditions(s.AdmissionChecks[i].Conditions)
	}
	slices.SortFunc(s.AdmissionChecks, func(a, b v1alpha1.AdmissionCheck) int {
		return compareReference(a.Reference, b.Reference)
	})

	for i := range s.Pods {
		normalizePod(&s.Pods[i])
	}
	slices.SortFunc(s.Pods, func(a, b v1alpha1.Pod) int {
		return compareReference(a.Reference, b.Reference)
	})

	for i := range s.Events {
		s.Events[i].ObservedTime = normalizeTime(s.Events[i].ObservedTime)
	}
	slices.SortFunc(s.Events, func(a, b v1alpha1.Event) int {
		return cmp.Or(
			cmp.Compare(a.ObservedTime, b.ObservedTime),
			compareReference(a.InvolvedObject, b.InvolvedObject),
			cmp.Compare(a.Reason, b.Reason),
			compareReference(a.Reference, b.Reference),
		)
	})
}

func normalizeJob(job *v1alpha1.Job) {
	job.CreationTime = normalizeTime(job.CreationTime)
	job.Conditions = normalizeConditions(job.Conditions)
	normalizeScheduling(&job.PodTemplate)
}

func normalizeWorkload(workload *v1alpha1.Workload) {
	workload.CreationTime = normalizeTime(workload.CreationTime)
	workload.Owners = normalizeOwners(workload.Owners)
	workload.PodSets = ensure(workload.PodSets)
	for i := range workload.PodSets {
		normalizeScheduling(&workload.PodSets[i].Scheduling)
	}
	slices.SortFunc(workload.PodSets, func(a, b v1alpha1.PodSetSummary) int {
		return cmp.Compare(a.Name, b.Name)
	})
	workload.Conditions = normalizeConditions(workload.Conditions)
	workload.Assignments = ensure(workload.Assignments)
	for i := range workload.Assignments {
		assignment := &workload.Assignments[i]
		assignment.Flavors = ensure(assignment.Flavors)
		slices.SortFunc(assignment.Flavors, func(a, b v1alpha1.FlavorAssignment) int {
			return cmp.Or(cmp.Compare(a.Resource, b.Resource), cmp.Compare(a.Flavor, b.Flavor))
		})
		assignment.ResourceUsage = normalizeNamedValues(assignment.ResourceUsage)
	}
	slices.SortFunc(workload.Assignments, func(a, b v1alpha1.PodSetAssignment) int {
		return cmp.Compare(a.Name, b.Name)
	})
	workload.AdmissionChecks = ensure(workload.AdmissionChecks)
	for i := range workload.AdmissionChecks {
		check := &workload.AdmissionChecks[i]
		check.LastTransitionTime = normalizeTime(check.LastTransitionTime)
		check.PodSetNames = ensure(check.PodSetNames)
		slices.Sort(check.PodSetNames)
	}
	slices.SortFunc(workload.AdmissionChecks, func(a, b v1alpha1.WorkloadAdmissionCheck) int {
		return cmp.Compare(a.Name, b.Name)
	})
}

func normalizePod(pod *v1alpha1.Pod) {
	pod.CreationTime = normalizeTime(pod.CreationTime)
	pod.Owners = normalizeOwners(pod.Owners)
	if pod.PodScheduled != nil {
		pod.PodScheduled.LastTransitionTime = normalizeTime(pod.PodScheduled.LastTransitionTime)
	}
	pod.ContainerStatuses = ensure(pod.ContainerStatuses)
	slices.SortFunc(pod.ContainerStatuses, func(a, b v1alpha1.ContainerStatus) int {
		return cmp.Compare(a.Name, b.Name)
	})
	normalizeScheduling(&pod.Scheduling)
}

func normalizeScheduling(spec *v1alpha1.SchedulingSpec) {
	spec.NodeSelector = ensure(spec.NodeSelector)
	slices.SortFunc(spec.NodeSelector, compareKeyValue)
	spec.Tolerations = ensure(spec.Tolerations)
	slices.SortFunc(spec.Tolerations, compareToleration)
	spec.TopologySpread = ensure(spec.TopologySpread)
	slices.SortFunc(spec.TopologySpread, func(a, b v1alpha1.TopologySpreadConstraint) int {
		return cmp.Or(
			cmp.Compare(a.TopologyKey, b.TopologyKey),
			cmp.Compare(a.WhenUnsatisfiable, b.WhenUnsatisfiable),
			cmp.Compare(a.MaxSkew, b.MaxSkew),
		)
	})
	spec.Containers = ensure(spec.Containers)
	for i := range spec.Containers {
		spec.Containers[i].Requests = normalizeNamedValues(spec.Containers[i].Requests)
		spec.Containers[i].Limits = normalizeNamedValues(spec.Containers[i].Limits)
	}
	slices.SortFunc(spec.Containers, func(a, b v1alpha1.ContainerResources) int {
		return cmp.Compare(a.Name, b.Name)
	})
}

func normalizeConditions(in []v1alpha1.Condition) []v1alpha1.Condition {
	in = ensure(in)
	for i := range in {
		in[i].LastTransitionTime = normalizeTime(in[i].LastTransitionTime)
	}
	slices.SortFunc(in, func(a, b v1alpha1.Condition) int {
		return cmp.Or(
			cmp.Compare(a.Type, b.Type),
			cmp.Compare(a.Status, b.Status),
			cmp.Compare(a.Reason, b.Reason),
			cmp.Compare(a.LastTransitionTime, b.LastTransitionTime),
			cmp.Compare(a.Message, b.Message),
		)
	})
	return in
}

func normalizeOwners(in []v1alpha1.OwnerReference) []v1alpha1.OwnerReference {
	in = ensure(in)
	slices.SortFunc(in, func(a, b v1alpha1.OwnerReference) int {
		return cmp.Or(
			cmp.Compare(a.APIVersion, b.APIVersion),
			cmp.Compare(a.Kind, b.Kind),
			cmp.Compare(a.Name, b.Name),
			cmp.Compare(a.UID, b.UID),
		)
	})
	return in
}

func normalizeNamedValues(in []v1alpha1.NamedValue) []v1alpha1.NamedValue {
	in = ensure(in)
	slices.SortFunc(in, func(a, b v1alpha1.NamedValue) int {
		return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.Value, b.Value))
	})
	return in
}

func compareReference(a, b v1alpha1.ObjectReference) int {
	return cmp.Or(
		cmp.Compare(a.APIVersion, b.APIVersion),
		cmp.Compare(a.Kind, b.Kind),
		cmp.Compare(a.Namespace, b.Namespace),
		cmp.Compare(a.Name, b.Name),
		cmp.Compare(a.UID, b.UID),
	)
}

func compareKeyValue(a, b v1alpha1.KeyValue) int {
	return cmp.Or(cmp.Compare(a.Key, b.Key), cmp.Compare(a.Value, b.Value))
}

func compareTaint(a, b v1alpha1.Taint) int {
	return cmp.Or(
		cmp.Compare(a.Key, b.Key),
		cmp.Compare(a.Effect, b.Effect),
		cmp.Compare(a.Value, b.Value),
	)
}

func compareToleration(a, b v1alpha1.Toleration) int {
	return cmp.Or(
		cmp.Compare(a.Key, b.Key),
		cmp.Compare(a.Operator, b.Operator),
		cmp.Compare(a.Value, b.Value),
		cmp.Compare(a.Effect, b.Effect),
		compareOptionalInt64(a.TolerationSeconds, b.TolerationSeconds),
	)
}

func compareOptionalInt64(a, b *int64) int {
	switch {
	case a == nil && b == nil:
		return 0
	case a == nil:
		return -1
	case b == nil:
		return 1
	default:
		return cmp.Compare(*a, *b)
	}
}

func normalizeTime(value string) string {
	if value == "" {
		return ""
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return value
	}
	return parsed.UTC().Format(time.RFC3339Nano)
}

func ensure[T any](in []T) []T {
	if in == nil {
		return []T{}
	}
	return in
}
