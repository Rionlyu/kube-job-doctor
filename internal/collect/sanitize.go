package collect

import (
	"fmt"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

func sanitizeJob(job *batchv1.Job) v1alpha1.Job {
	return v1alpha1.Job{
		Reference:             objectReference("batch/v1", "Job", job.ObjectMeta),
		CreationTime:          formatTime(job.CreationTimestamp.Time),
		Generation:            job.Generation,
		QueueNameLabel:        job.Labels[lineage.QueueNameLabel],
		ManagedBy:             copyPointer(job.Spec.ManagedBy),
		Suspend:               copyPointer(job.Spec.Suspend),
		Completions:           copyPointer(job.Spec.Completions),
		Parallelism:           copyPointer(job.Spec.Parallelism),
		ActiveDeadlineSeconds: copyPointer(job.Spec.ActiveDeadlineSeconds),
		Conditions:            sanitizeJobConditions(job.Status.Conditions),
		Status: v1alpha1.JobStatusCounts{
			Active:      job.Status.Active,
			Ready:       copyPointer(job.Status.Ready),
			Succeeded:   job.Status.Succeeded,
			Failed:      job.Status.Failed,
			Terminating: copyPointer(job.Status.Terminating),
		},
		PodTemplate: sanitizePodSpec(job.Spec.Template.Spec),
	}
}

func sanitizeWorkload(workload *kueuev1beta2.Workload, job *batchv1.Job) v1alpha1.Workload {
	out := v1alpha1.Workload{
		Reference:       objectReference(kueueGroupVersion, "Workload", workload.ObjectMeta),
		CreationTime:    formatTime(workload.CreationTimestamp.Time),
		Generation:      workload.Generation,
		QueueName:       string(workload.Spec.QueueName),
		Active:          copyPointer(workload.Spec.Active),
		Owners:          sanitizeVerifiedJobOwner(workload.OwnerReferences, job),
		PodSets:         make([]v1alpha1.PodSetSummary, 0, len(workload.Spec.PodSets)),
		Conditions:      sanitizeMetaConditions(workload.Status.Conditions),
		Assignments:     []v1alpha1.PodSetAssignment{},
		AdmissionChecks: make([]v1alpha1.WorkloadAdmissionCheck, 0, len(workload.Status.AdmissionChecks)),
	}
	for _, podSet := range workload.Spec.PodSets {
		out.PodSets = append(out.PodSets, v1alpha1.PodSetSummary{
			Name:       string(podSet.Name),
			Count:      podSet.Count,
			Scheduling: sanitizePodSpec(podSet.Template.Spec),
		})
	}
	if workload.Status.Admission != nil {
		out.ClusterQueue = string(workload.Status.Admission.ClusterQueue)
		out.Assignments = make([]v1alpha1.PodSetAssignment, 0, len(workload.Status.Admission.PodSetAssignments))
		for _, assignment := range workload.Status.Admission.PodSetAssignments {
			sanitized := v1alpha1.PodSetAssignment{
				Name:          string(assignment.Name),
				Count:         copyPointer(assignment.Count),
				Flavors:       make([]v1alpha1.FlavorAssignment, 0, len(assignment.Flavors)),
				ResourceUsage: resourceList(assignment.ResourceUsage),
			}
			for resourceName, flavorName := range assignment.Flavors {
				sanitized.Flavors = append(sanitized.Flavors, v1alpha1.FlavorAssignment{
					Resource: string(resourceName),
					Flavor:   string(flavorName),
				})
			}
			switch {
			case assignment.TopologyAssignment != nil:
				sanitized.Topology = fmt.Sprintf(
					"assigned:%d-levels/%d-slices",
					len(assignment.TopologyAssignment.Levels),
					len(assignment.TopologyAssignment.Slices),
				)
			case assignment.DelayedTopologyRequest != nil:
				sanitized.Topology = "delayed:" + string(*assignment.DelayedTopologyRequest)
			}
			out.Assignments = append(out.Assignments, sanitized)
		}
	}
	for _, check := range workload.Status.AdmissionChecks {
		sanitized := v1alpha1.WorkloadAdmissionCheck{
			Name:               string(check.Name),
			State:              string(check.State),
			Message:            sanitizeControllerMessage(check.Message),
			LastTransitionTime: formatTime(check.LastTransitionTime.Time),
			PodSetNames:        make([]string, 0, len(check.PodSetUpdates)),
		}
		for _, update := range check.PodSetUpdates {
			sanitized.PodSetNames = append(sanitized.PodSetNames, string(update.Name))
		}
		out.AdmissionChecks = append(out.AdmissionChecks, sanitized)
	}
	return out
}

func sanitizeLocalQueue(queue *kueuev1beta2.LocalQueue) v1alpha1.LocalQueue {
	out := v1alpha1.LocalQueue{
		Reference:    objectReference(kueueGroupVersion, "LocalQueue", queue.ObjectMeta),
		Generation:   queue.Generation,
		ClusterQueue: string(queue.Spec.ClusterQueue),
		Conditions:   sanitizeMetaConditions(queue.Status.Conditions),
		Reservations: []v1alpha1.NamedValue{},
	}
	if queue.Spec.StopPolicy != nil {
		out.StopPolicy = string(*queue.Spec.StopPolicy)
	}
	for _, flavor := range queue.Status.FlavorsReservation {
		for _, resource := range flavor.Resources {
			out.Reservations = append(out.Reservations, v1alpha1.NamedValue{
				Name:  string(flavor.Name) + "/" + string(resource.Name),
				Value: resource.Total.String(),
			})
		}
	}
	return out
}

func sanitizeClusterQueue(queue *kueuev1beta2.ClusterQueue) v1alpha1.ClusterQueue {
	out := v1alpha1.ClusterQueue{
		Reference:       objectReference(kueueGroupVersion, "ClusterQueue", queue.ObjectMeta),
		Generation:      queue.Generation,
		Cohort:          string(queue.Spec.CohortName),
		Conditions:      sanitizeMetaConditions(queue.Status.Conditions),
		AdmissionChecks: []string{},
		Quotas:          []v1alpha1.FlavorQuota{},
	}
	if queue.Spec.StopPolicy != nil {
		out.StopPolicy = string(*queue.Spec.StopPolicy)
	}
	if queue.Spec.AdmissionChecksStrategy != nil {
		for _, rule := range queue.Spec.AdmissionChecksStrategy.AdmissionChecks {
			out.AdmissionChecks = append(out.AdmissionChecks, string(rule.Name))
		}
	}
	for _, group := range queue.Spec.ResourceGroups {
		for _, flavor := range group.Flavors {
			sanitized := v1alpha1.FlavorQuota{
				Flavor:    string(flavor.Name),
				Resources: make([]v1alpha1.ResourceQuota, 0, len(flavor.Resources)),
			}
			for _, resource := range flavor.Resources {
				quota := v1alpha1.ResourceQuota{
					Resource:     string(resource.Name),
					NominalQuota: resource.NominalQuota.String(),
				}
				if resource.BorrowingLimit != nil {
					quota.BorrowingLimit = resource.BorrowingLimit.String()
				}
				if resource.LendingLimit != nil {
					quota.LendingLimit = resource.LendingLimit.String()
				}
				sanitized.Resources = append(sanitized.Resources, quota)
			}
			out.Quotas = append(out.Quotas, sanitized)
		}
	}
	return out
}

func sanitizeResourceFlavor(flavor *kueuev1beta2.ResourceFlavor) v1alpha1.ResourceFlavor {
	out := v1alpha1.ResourceFlavor{
		Reference:   objectReference(kueueGroupVersion, "ResourceFlavor", flavor.ObjectMeta),
		NodeLabels:  make([]v1alpha1.KeyValue, 0, len(flavor.Spec.NodeLabels)),
		NodeTaints:  make([]v1alpha1.Taint, 0, len(flavor.Spec.NodeTaints)),
		Tolerations: sanitizeTolerations(flavor.Spec.Tolerations),
	}
	for key, value := range flavor.Spec.NodeLabels {
		out.NodeLabels = append(out.NodeLabels, v1alpha1.KeyValue{
			Key:   key,
			Value: sanitizeNodeLabelValue(key, value),
		})
	}
	for _, taint := range flavor.Spec.NodeTaints {
		out.NodeTaints = append(out.NodeTaints, v1alpha1.Taint{
			Key:    taint.Key,
			Value:  taint.Value,
			Effect: string(taint.Effect),
		})
	}
	if flavor.Spec.TopologyName != nil {
		out.TopologyName = string(*flavor.Spec.TopologyName)
	}
	return out
}

func sanitizeAdmissionCheck(check *kueuev1beta2.AdmissionCheck) v1alpha1.AdmissionCheck {
	return v1alpha1.AdmissionCheck{
		Reference:      objectReference(kueueGroupVersion, "AdmissionCheck", check.ObjectMeta),
		ControllerName: check.Spec.ControllerName,
		Conditions:     sanitizeMetaConditions(check.Status.Conditions),
	}
}

func sanitizePod(pod *corev1.Pod, job *batchv1.Job) v1alpha1.Pod {
	out := v1alpha1.Pod{
		Reference:         objectReference("v1", "Pod", pod.ObjectMeta),
		CreationTime:      formatTime(pod.CreationTimestamp.Time),
		Owners:            sanitizeVerifiedJobOwner(pod.OwnerReferences, job),
		Phase:             string(pod.Status.Phase),
		HasNominatedNode:  pod.Status.NominatedNodeName != "",
		ContainerStatuses: []v1alpha1.ContainerStatus{},
		Scheduling:        sanitizePodSpec(pod.Spec),
	}
	for _, condition := range pod.Status.Conditions {
		if condition.Type != corev1.PodScheduled {
			continue
		}
		observedGeneration := condition.ObservedGeneration
		out.PodScheduled = &v1alpha1.Condition{
			Type:               string(condition.Type),
			Status:             string(condition.Status),
			Reason:             condition.Reason,
			Message:            sanitizeControllerMessage(condition.Message),
			LastTransitionTime: formatTime(condition.LastTransitionTime.Time),
			ObservedGeneration: &observedGeneration,
		}
		break
	}
	statuses := make([]corev1.ContainerStatus, 0, len(pod.Status.InitContainerStatuses)+len(pod.Status.ContainerStatuses))
	statuses = append(statuses, pod.Status.InitContainerStatuses...)
	statuses = append(statuses, pod.Status.ContainerStatuses...)
	for _, status := range statuses {
		sanitized := v1alpha1.ContainerStatus{
			Name:         status.Name,
			Ready:        status.Ready,
			RestartCount: status.RestartCount,
		}
		if status.State.Waiting != nil {
			sanitized.WaitingReason = status.State.Waiting.Reason
			if status.State.Waiting.Message != "" {
				sanitized.WaitingMessage = redactFreeText(status.State.Waiting.Message)
			}
		}
		if status.State.Terminated != nil {
			sanitized.TerminatedReason = status.State.Terminated.Reason
			exitCode := status.State.Terminated.ExitCode
			sanitized.TerminatedExitCode = &exitCode
		}
		out.ContainerStatuses = append(out.ContainerStatuses, sanitized)
	}
	return out
}

func sanitizeVerifiedJobOwner(owners []metav1.OwnerReference, job *batchv1.Job) []v1alpha1.OwnerReference {
	out := []v1alpha1.OwnerReference{}
	if job == nil {
		return out
	}
	for _, owner := range owners {
		if owner.Controller == nil || !*owner.Controller ||
			owner.APIVersion != "batch/v1" || owner.Kind != "Job" ||
			owner.Name != job.Name || owner.UID != job.UID {
			continue
		}
		out = append(out, sanitizeOwners([]metav1.OwnerReference{owner})...)
		break
	}
	return out
}

func sanitizeEvent(event *corev1.Event, redact bool) v1alpha1.Event {
	message, messageRedacted := sanitizeFreeText(event.Message, redact)
	count := event.Count
	if event.Series != nil && event.Series.Count > count {
		count = event.Series.Count
	}
	reporter := event.ReportingController
	if reporter == "" {
		reporter = event.Source.Component
	}
	return v1alpha1.Event{
		Reference:           objectReference("v1", "Event", event.ObjectMeta),
		InvolvedObject:      coreObjectReference(event.InvolvedObject),
		Type:                event.Type,
		Reason:              event.Reason,
		Message:             message,
		MessageRedacted:     messageRedacted,
		Count:               count,
		ObservedTime:        eventObservedTime(event),
		ReportingController: reporter,
	}
}

func sanitizePodSpec(spec corev1.PodSpec) v1alpha1.SchedulingSpec {
	out := v1alpha1.SchedulingSpec{
		SchedulerName:     spec.SchedulerName,
		PriorityClassName: spec.PriorityClassName,
		NodeSelector:      make([]v1alpha1.KeyValue, 0, len(spec.NodeSelector)),
		Tolerations:       sanitizeTolerations(spec.Tolerations),
		TopologySpread:    make([]v1alpha1.TopologySpreadConstraint, 0, len(spec.TopologySpreadConstraints)),
		Containers:        make([]v1alpha1.ContainerResources, 0, len(spec.InitContainers)+len(spec.Containers)),
	}
	if spec.RuntimeClassName != nil {
		out.RuntimeClassName = *spec.RuntimeClassName
	}
	for key, value := range spec.NodeSelector {
		out.NodeSelector = append(out.NodeSelector, v1alpha1.KeyValue{
			Key:   key,
			Value: sanitizeNodeLabelValue(key, value),
		})
	}
	out.Affinity = affinitySummary(spec.Affinity)
	for _, constraint := range spec.TopologySpreadConstraints {
		out.TopologySpread = append(out.TopologySpread, v1alpha1.TopologySpreadConstraint{
			MaxSkew:           constraint.MaxSkew,
			TopologyKey:       constraint.TopologyKey,
			WhenUnsatisfiable: string(constraint.WhenUnsatisfiable),
			MinDomains:        copyPointer(constraint.MinDomains),
			SelectorPresent:   constraint.LabelSelector != nil,
		})
	}
	containers := make([]corev1.Container, 0, len(spec.InitContainers)+len(spec.Containers))
	containers = append(containers, spec.InitContainers...)
	containers = append(containers, spec.Containers...)
	for _, container := range containers {
		out.Containers = append(out.Containers, v1alpha1.ContainerResources{
			Name:        container.Name,
			ImageDigest: snapshotio.RedactImage(container.Image),
			Requests:    resourceList(container.Resources.Requests),
			Limits:      resourceList(container.Resources.Limits),
		})
	}
	return out
}

func affinitySummary(affinity *corev1.Affinity) v1alpha1.AffinitySummary {
	if affinity == nil {
		return v1alpha1.AffinitySummary{}
	}
	out := v1alpha1.AffinitySummary{
		NodeAffinityPresent:    affinity.NodeAffinity != nil,
		PodAffinityPresent:     affinity.PodAffinity != nil,
		PodAntiAffinityPresent: affinity.PodAntiAffinity != nil,
	}
	if affinity.NodeAffinity != nil {
		if affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution != nil {
			out.RequiredTermCount += len(affinity.NodeAffinity.RequiredDuringSchedulingIgnoredDuringExecution.NodeSelectorTerms)
		}
		out.PreferredTermCount += len(affinity.NodeAffinity.PreferredDuringSchedulingIgnoredDuringExecution)
	}
	if affinity.PodAffinity != nil {
		out.RequiredTermCount += len(affinity.PodAffinity.RequiredDuringSchedulingIgnoredDuringExecution)
		out.PreferredTermCount += len(affinity.PodAffinity.PreferredDuringSchedulingIgnoredDuringExecution)
	}
	if affinity.PodAntiAffinity != nil {
		out.RequiredTermCount += len(affinity.PodAntiAffinity.RequiredDuringSchedulingIgnoredDuringExecution)
		out.PreferredTermCount += len(affinity.PodAntiAffinity.PreferredDuringSchedulingIgnoredDuringExecution)
	}
	return out
}

func sanitizeTolerations(in []corev1.Toleration) []v1alpha1.Toleration {
	out := make([]v1alpha1.Toleration, 0, len(in))
	for _, toleration := range in {
		out = append(out, v1alpha1.Toleration{
			Key:               toleration.Key,
			Operator:          string(toleration.Operator),
			Value:             toleration.Value,
			Effect:            string(toleration.Effect),
			TolerationSeconds: copyPointer(toleration.TolerationSeconds),
		})
	}
	return out
}

func resourceList(in corev1.ResourceList) []v1alpha1.NamedValue {
	out := make([]v1alpha1.NamedValue, 0, len(in))
	for name, quantity := range in {
		out = append(out, v1alpha1.NamedValue{Name: string(name), Value: quantity.String()})
	}
	return out
}

func sanitizeJobConditions(in []batchv1.JobCondition) []v1alpha1.Condition {
	out := make([]v1alpha1.Condition, 0, len(in))
	for _, condition := range in {
		out = append(out, v1alpha1.Condition{
			Type:               string(condition.Type),
			Status:             string(condition.Status),
			Reason:             condition.Reason,
			Message:            sanitizeControllerMessage(condition.Message),
			LastTransitionTime: formatTime(condition.LastTransitionTime.Time),
		})
	}
	return out
}

func sanitizeMetaConditions(in []metav1.Condition) []v1alpha1.Condition {
	out := make([]v1alpha1.Condition, 0, len(in))
	for _, condition := range in {
		observedGeneration := condition.ObservedGeneration
		out = append(out, v1alpha1.Condition{
			Type:               condition.Type,
			Status:             string(condition.Status),
			Reason:             condition.Reason,
			Message:            sanitizeControllerMessage(condition.Message),
			LastTransitionTime: formatTime(condition.LastTransitionTime.Time),
			ObservedGeneration: &observedGeneration,
		})
	}
	return out
}

func sanitizeOwners(in []metav1.OwnerReference) []v1alpha1.OwnerReference {
	out := make([]v1alpha1.OwnerReference, 0, len(in))
	for _, owner := range in {
		out = append(out, v1alpha1.OwnerReference{
			APIVersion: owner.APIVersion,
			Kind:       owner.Kind,
			Name:       owner.Name,
			UID:        string(owner.UID),
			Controller: owner.Controller != nil && *owner.Controller,
		})
	}
	return out
}

func objectReference(apiVersion, kind string, metadata metav1.ObjectMeta) v1alpha1.ObjectReference {
	return v1alpha1.ObjectReference{
		APIVersion: apiVersion,
		Kind:       kind,
		Namespace:  metadata.Namespace,
		Name:       metadata.Name,
		UID:        string(metadata.UID),
	}
}

func coreObjectReference(reference corev1.ObjectReference) v1alpha1.ObjectReference {
	return v1alpha1.ObjectReference{
		APIVersion: reference.APIVersion,
		Kind:       reference.Kind,
		Namespace:  reference.Namespace,
		Name:       reference.Name,
		UID:        string(reference.UID),
	}
}

func eventObservedTime(event *corev1.Event) string {
	var latest time.Time
	candidates := []time.Time{
		event.EventTime.Time,
		event.LastTimestamp.Time,
		event.FirstTimestamp.Time,
		event.CreationTimestamp.Time,
	}
	if event.Series != nil {
		candidates = append(candidates, event.Series.LastObservedTime.Time)
	}
	for _, candidate := range candidates {
		if candidate.After(latest) {
			latest = candidate
		}
	}
	return formatTime(latest)
}

func formatTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}

func copyPointer[T any](in *T) *T {
	if in == nil {
		return nil
	}
	out := *in
	return &out
}
