package snapshot

import (
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// Validate checks v0.1 semantic invariants. When requireDigest is false, an
// empty digest is accepted for content that is about to be sealed.
func Validate(in v1alpha1.WorkloadSnapshot, requireDigest bool) error {
	if in.APIVersion != v1alpha1.APIVersion {
		return fmt.Errorf("invalid snapshot apiVersion %q", in.APIVersion)
	}
	if in.Kind != v1alpha1.SnapshotKind {
		return fmt.Errorf("invalid snapshot kind %q", in.Kind)
	}
	if in.SchemaVersion != v1alpha1.SchemaVersion {
		return fmt.Errorf("unsupported snapshot schemaVersion %q", in.SchemaVersion)
	}
	if in.ToolVersion == "" {
		return errors.New("snapshot toolVersion is required")
	}
	if err := validTimestamp("collectionTime", in.CollectionTime, true); err != nil {
		return err
	}
	if in.Subject.APIVersion == "" || in.Subject.Kind == "" || in.Subject.Namespace == "" || in.Subject.Name == "" {
		return errors.New("snapshot subject requires apiVersion, kind, namespace, and name")
	}
	switch {
	case in.Subject.APIVersion == "batch/v1" && in.Subject.Kind == "Job":
	case in.Subject.APIVersion == "kueue.x-k8s.io/v1beta2" && in.Subject.Kind == "Workload":
	default:
		return fmt.Errorf("unsupported snapshot subject %s %s", in.Subject.APIVersion, in.Subject.Kind)
	}
	if in.KueueAPIVersion != "kueue.x-k8s.io/v1beta2" {
		return fmt.Errorf("unsupported Kueue API version %q", in.KueueAPIVersion)
	}
	if in.DigestAlgorithm != v1alpha1.DigestAlgorithmSHA256 {
		return fmt.Errorf("unsupported snapshot digest algorithm %q", in.DigestAlgorithm)
	}
	if requireDigest || in.Digest != "" {
		if len(in.Digest) != digestHexLength {
			return errors.New("snapshot digest must be a 64-character SHA-256 hex value")
		}
		if _, err := hex.DecodeString(in.Digest); err != nil {
			return fmt.Errorf("snapshot digest is not hexadecimal: %w", err)
		}
		if in.Digest != strings.ToLower(in.Digest) {
			return errors.New("snapshot digest must use lowercase hexadecimal")
		}
	}
	if err := validateResolution(in); err != nil {
		return err
	}
	if err := validateSchemaSemantics(in); err != nil {
		return err
	}
	if err := validateRedactionMarkers(in); err != nil {
		return err
	}
	return validateTimestamps(in)
}

func validateSchemaSemantics(in v1alpha1.WorkloadSnapshot) error {
	if err := validateObjectReference("subject", in.Subject); err != nil {
		return err
	}
	for i, reference := range in.Resolution.WorkloadCandidates {
		if err := validateObjectReference(fmt.Sprintf("resolution.workloadCandidates[%d]", i), reference); err != nil {
			return err
		}
	}
	if in.Job != nil {
		if err := validateObjectReference("job.reference", in.Job.Reference); err != nil {
			return err
		}
		if in.Job.ManagedBy != nil && *in.Job.ManagedBy == "" {
			return errors.New("job.managedBy must not be empty when present")
		}
		if in.Job.Generation < 0 || negativeInt32(in.Job.Completions) || negativeInt32(in.Job.Parallelism) ||
			negativeInt64(in.Job.ActiveDeadlineSeconds) || in.Job.Status.Active < 0 || in.Job.Status.Succeeded < 0 ||
			in.Job.Status.Failed < 0 || negativeInt32(in.Job.Status.Ready) || negativeInt32(in.Job.Status.Terminating) {
			return errors.New("job generations, limits, and status counts must not be negative")
		}
		if err := validateConditions("job.conditions", in.Job.Conditions); err != nil {
			return err
		}
		if err := validateSchedulingSpec("job.podTemplate", in.Job.PodTemplate); err != nil {
			return err
		}
	}
	if in.Workload != nil {
		if err := validateObjectReference("workload.reference", in.Workload.Reference); err != nil {
			return err
		}
		if in.Workload.Generation < 0 {
			return errors.New("workload generation must not be negative")
		}
		if err := validateOwnerReferences("workload.owners", in.Workload.Owners); err != nil {
			return err
		}
		if err := validateConditions("workload.conditions", in.Workload.Conditions); err != nil {
			return err
		}
		for i, podSet := range in.Workload.PodSets {
			if podSet.Count < 0 {
				return fmt.Errorf("workload.podSets[%d].count must not be negative", i)
			}
			if err := validateSchedulingSpec(fmt.Sprintf("workload.podSets[%d].scheduling", i), podSet.Scheduling); err != nil {
				return err
			}
		}
		for i, assignment := range in.Workload.Assignments {
			if negativeInt32(assignment.Count) {
				return fmt.Errorf("workload.assignments[%d].count must not be negative", i)
			}
		}
	}
	if in.LocalQueue != nil {
		if err := validateObjectReference("localQueue.reference", in.LocalQueue.Reference); err != nil {
			return err
		}
		if in.LocalQueue.Generation < 0 {
			return errors.New("localQueue generation must not be negative")
		}
		if err := validateConditions("localQueue.conditions", in.LocalQueue.Conditions); err != nil {
			return err
		}
	}
	if in.ClusterQueue != nil {
		if err := validateObjectReference("clusterQueue.reference", in.ClusterQueue.Reference); err != nil {
			return err
		}
		if in.ClusterQueue.Generation < 0 {
			return errors.New("clusterQueue generation must not be negative")
		}
		if err := validateConditions("clusterQueue.conditions", in.ClusterQueue.Conditions); err != nil {
			return err
		}
	}
	for i, flavor := range in.ResourceFlavors {
		if err := validateObjectReference(fmt.Sprintf("resourceFlavors[%d].reference", i), flavor.Reference); err != nil {
			return err
		}
	}
	for i, check := range in.AdmissionChecks {
		if err := validateObjectReference(fmt.Sprintf("admissionChecks[%d].reference", i), check.Reference); err != nil {
			return err
		}
		if err := validateConditions(fmt.Sprintf("admissionChecks[%d].conditions", i), check.Conditions); err != nil {
			return err
		}
	}
	for i, pod := range in.Pods {
		if err := validateObjectReference(fmt.Sprintf("pods[%d].reference", i), pod.Reference); err != nil {
			return err
		}
		if err := validateOwnerReferences(fmt.Sprintf("pods[%d].owners", i), pod.Owners); err != nil {
			return err
		}
		if pod.PodScheduled != nil {
			if err := validateConditions(fmt.Sprintf("pods[%d].podScheduled", i), []v1alpha1.Condition{*pod.PodScheduled}); err != nil {
				return err
			}
		}
		for j, status := range pod.ContainerStatuses {
			if status.Name == "" {
				return fmt.Errorf("pods[%d].containerStatuses[%d].name is required", i, j)
			}
			if status.RestartCount < 0 {
				return fmt.Errorf("pods[%d].containerStatuses[%d].restartCount must not be negative", i, j)
			}
		}
		if err := validateSchedulingSpec(fmt.Sprintf("pods[%d].scheduling", i), pod.Scheduling); err != nil {
			return err
		}
	}
	for i, event := range in.Events {
		if err := validateObjectReference(fmt.Sprintf("events[%d].reference", i), event.Reference); err != nil {
			return err
		}
		if err := validateObjectReference(fmt.Sprintf("events[%d].involvedObject", i), event.InvolvedObject); err != nil {
			return err
		}
		if event.Count < 0 {
			return fmt.Errorf("events[%d].count must not be negative", i)
		}
	}
	return nil
}

func validateObjectReference(location string, reference v1alpha1.ObjectReference) error {
	if reference.APIVersion == "" || reference.Kind == "" || reference.Name == "" {
		return fmt.Errorf("%s requires apiVersion, kind, and name", location)
	}
	return nil
}

func validateOwnerReferences(location string, references []v1alpha1.OwnerReference) error {
	for i, reference := range references {
		if reference.APIVersion == "" || reference.Kind == "" || reference.Name == "" {
			return fmt.Errorf("%s[%d] requires apiVersion, kind, and name", location, i)
		}
	}
	return nil
}

func validateConditions(location string, conditions []v1alpha1.Condition) error {
	for i, condition := range conditions {
		if condition.Type == "" || condition.Status == "" {
			return fmt.Errorf("%s[%d] requires type and status", location, i)
		}
		if negativeInt64(condition.ObservedGeneration) {
			return fmt.Errorf("%s[%d].observedGeneration must not be negative", location, i)
		}
	}
	return nil
}

func validateSchedulingSpec(location string, spec v1alpha1.SchedulingSpec) error {
	if spec.Affinity.RequiredTermCount < 0 || spec.Affinity.PreferredTermCount < 0 {
		return fmt.Errorf("%s affinity term counts must not be negative", location)
	}
	for i, constraint := range spec.TopologySpread {
		if constraint.MaxSkew < 1 {
			return fmt.Errorf("%s.topologySpread[%d].maxSkew must be positive", location, i)
		}
		if constraint.MinDomains != nil && *constraint.MinDomains < 1 {
			return fmt.Errorf("%s.topologySpread[%d].minDomains must be positive", location, i)
		}
	}
	for i, container := range spec.Containers {
		if container.Name == "" {
			return fmt.Errorf("%s.containers[%d].name is required", location, i)
		}
	}
	return nil
}

func negativeInt32(value *int32) bool {
	return value != nil && *value < 0
}

func negativeInt64(value *int64) bool {
	return value != nil && *value < 0
}

func validateResolution(in v1alpha1.WorkloadSnapshot) error {
	states := []struct {
		name  string
		state v1alpha1.ResolutionState
	}{
		{"jobOwnerState", in.Resolution.JobOwnerState},
		{"workloadState", in.Resolution.WorkloadState},
		{"localQueueState", in.Resolution.LocalQueueState},
		{"clusterQueueState", in.Resolution.ClusterQueueState},
		{"resourceFlavorsState", in.Resolution.ResourceFlavorsState},
		{"admissionChecksState", in.Resolution.AdmissionChecksState},
		{"podsState", in.Resolution.PodsState},
		{"eventsState", in.Resolution.EventsState},
	}
	for _, item := range states {
		switch item.state {
		case v1alpha1.ResolutionFound, v1alpha1.ResolutionAbsent,
			v1alpha1.ResolutionAmbiguous, v1alpha1.ResolutionUnsupported,
			v1alpha1.ResolutionNotCollected:
		default:
			return fmt.Errorf("invalid resolution %s %q", item.name, item.state)
		}
	}
	switch in.Resolution.QueueNameSource {
	case v1alpha1.QueueNameSourceWorkload, v1alpha1.QueueNameSourceJobLabel,
		v1alpha1.QueueNameSourceDefault, v1alpha1.QueueNameSourceNone:
	default:
		return fmt.Errorf("invalid queueNameSource %q", in.Resolution.QueueNameSource)
	}
	if in.Resolution.QueueNameSource == v1alpha1.QueueNameSourceNone && in.Resolution.QueueName != "" {
		return errors.New("queueName must be empty when queueNameSource is none")
	}
	if in.Resolution.QueueNameSource != v1alpha1.QueueNameSourceNone && in.Resolution.QueueName == "" {
		return errors.New("queueName is required when a queue source is present")
	}
	if in.Resolution.WorkloadState == v1alpha1.ResolutionFound && in.Workload == nil {
		return errors.New("workloadState found requires workload")
	}
	if in.Resolution.WorkloadState != v1alpha1.ResolutionFound && in.Workload != nil {
		return errors.New("workload is only valid when workloadState is found")
	}
	if in.Resolution.WorkloadState == v1alpha1.ResolutionAmbiguous && len(in.Resolution.WorkloadCandidates) < 2 {
		return errors.New("ambiguous workload resolution requires at least two candidates")
	}
	if in.Resolution.LocalQueueState == v1alpha1.ResolutionFound && in.LocalQueue == nil {
		return errors.New("localQueueState found requires localQueue")
	}
	if in.Resolution.LocalQueueState != v1alpha1.ResolutionFound && in.LocalQueue != nil {
		return errors.New("localQueue is only valid when localQueueState is found")
	}
	if in.Resolution.ClusterQueueState == v1alpha1.ResolutionFound && in.ClusterQueue == nil {
		return errors.New("clusterQueueState found requires clusterQueue")
	}
	if in.Resolution.ClusterQueueState != v1alpha1.ResolutionFound && in.ClusterQueue != nil {
		return errors.New("clusterQueue is only valid when clusterQueueState is found")
	}
	if in.Resolution.JobOwnerState == v1alpha1.ResolutionFound && in.Job == nil {
		return errors.New("jobOwnerState found requires job")
	}
	if in.Resolution.JobOwnerState != v1alpha1.ResolutionFound && in.Job != nil {
		return errors.New("job is only valid when jobOwnerState is found")
	}
	if in.Subject.Kind == "Job" && in.Job == nil {
		return errors.New("job subject requires sanitized job")
	}
	if in.Subject.Kind == "Job" && in.Job != nil && !sameReference(in.Subject, in.Job.Reference) {
		return errors.New("job subject does not match sanitized job")
	}
	if in.Subject.Kind == "Workload" {
		if in.Workload == nil || in.Resolution.WorkloadState != v1alpha1.ResolutionFound {
			return errors.New("workload subject requires a resolved sanitized workload")
		}
		if !sameReference(in.Subject, in.Workload.Reference) {
			return errors.New("workload subject does not match sanitized workload")
		}
	}
	return nil
}

func validateTimestamps(in v1alpha1.WorkloadSnapshot) error {
	if in.Job != nil {
		if err := validTimestamp("job.creationTime", in.Job.CreationTime, false); err != nil {
			return err
		}
	}
	if in.Workload != nil {
		if err := validTimestamp("workload.creationTime", in.Workload.CreationTime, false); err != nil {
			return err
		}
		for i, check := range in.Workload.AdmissionChecks {
			if err := validTimestamp(fmt.Sprintf("workload.admissionChecks[%d].lastTransitionTime", i), check.LastTransitionTime, false); err != nil {
				return err
			}
		}
	}
	for i, pod := range in.Pods {
		if err := validTimestamp(fmt.Sprintf("pods[%d].creationTime", i), pod.CreationTime, false); err != nil {
			return err
		}
	}
	for i, condition := range allConditions(in) {
		if err := validTimestamp(fmt.Sprintf("condition[%d].lastTransitionTime", i), condition.LastTransitionTime, false); err != nil {
			return err
		}
	}
	for i, event := range in.Events {
		if err := validTimestamp(fmt.Sprintf("events[%d].observedTime", i), event.ObservedTime, false); err != nil {
			return err
		}
	}
	return nil
}

func validateRedactionMarkers(in v1alpha1.WorkloadSnapshot) error {
	if in.SourceContext != "" && !validShortDigestMarker(in.SourceContext, "context:sha256:") {
		return errors.New("sourceContext must be an allowlisted context digest marker")
	}
	type namedSpec struct {
		name string
		spec v1alpha1.SchedulingSpec
	}
	var specs []namedSpec
	if in.Job != nil {
		specs = append(specs, namedSpec{name: "job.podTemplate", spec: in.Job.PodTemplate})
	}
	if in.Workload != nil {
		for i, podSet := range in.Workload.PodSets {
			specs = append(specs, namedSpec{name: fmt.Sprintf("workload.podSets[%d].scheduling", i), spec: podSet.Scheduling})
		}
	}
	for i, pod := range in.Pods {
		specs = append(specs, namedSpec{name: fmt.Sprintf("pods[%d].scheduling", i), spec: pod.Scheduling})
		for j, status := range pod.ContainerStatuses {
			if status.WaitingMessage != "" && !validShortDigestMarker(status.WaitingMessage, "redacted:sha256:") {
				return fmt.Errorf("pods[%d].containerStatuses[%d].waitingMessage must be a redacted digest marker", i, j)
			}
		}
	}
	for _, item := range specs {
		for i, selector := range item.spec.NodeSelector {
			if isHostnameKey(selector.Key) && !validShortDigestMarker(selector.Value, "redacted:sha256:") {
				return fmt.Errorf("%s.nodeSelector[%d].value must be a redacted digest marker for hostname keys", item.name, i)
			}
		}
		for i, container := range item.spec.Containers {
			if container.ImageDigest != "" && !validShortDigestMarker(container.ImageDigest, "sha256:") {
				return fmt.Errorf("%s.containers[%d].imageDigest must be a sanitized digest marker", item.name, i)
			}
		}
	}
	for i, flavor := range in.ResourceFlavors {
		for j, label := range flavor.NodeLabels {
			if isHostnameKey(label.Key) && !validShortDigestMarker(label.Value, "redacted:sha256:") {
				return fmt.Errorf("resourceFlavors[%d].nodeLabels[%d].value must be a redacted digest marker for hostname keys", i, j)
			}
		}
	}
	for i, event := range in.Events {
		if event.MessageRedacted && !validShortDigestMarker(event.Message, "redacted:sha256:") {
			return fmt.Errorf("events[%d].message must be a redacted digest marker when messageRedacted is true", i)
		}
	}
	return nil
}

func isHostnameKey(key string) bool {
	key = strings.ToLower(key)
	return key == "hostname" || strings.HasSuffix(key, "/hostname")
}

func validShortDigestMarker(value, prefix string) bool {
	if len(value) != len(prefix)+redactionDigestBytes*2 || !strings.HasPrefix(value, prefix) {
		return false
	}
	digest := value[len(prefix):]
	if digest != strings.ToLower(digest) {
		return false
	}
	_, err := hex.DecodeString(digest)
	return err == nil
}

func validTimestamp(field, value string, required bool) error {
	if value == "" {
		if required {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
	if _, err := time.Parse(time.RFC3339Nano, value); err != nil {
		return fmt.Errorf("%s is not RFC3339: %w", field, err)
	}
	return nil
}

func allConditions(in v1alpha1.WorkloadSnapshot) []v1alpha1.Condition {
	var conditions []v1alpha1.Condition
	if in.Job != nil {
		conditions = append(conditions, in.Job.Conditions...)
	}
	if in.Workload != nil {
		conditions = append(conditions, in.Workload.Conditions...)
	}
	if in.LocalQueue != nil {
		conditions = append(conditions, in.LocalQueue.Conditions...)
	}
	if in.ClusterQueue != nil {
		conditions = append(conditions, in.ClusterQueue.Conditions...)
	}
	for _, check := range in.AdmissionChecks {
		conditions = append(conditions, check.Conditions...)
	}
	for _, pod := range in.Pods {
		if pod.PodScheduled != nil {
			conditions = append(conditions, *pod.PodScheduled)
		}
	}
	return conditions
}

func validateRequiredSlices(in v1alpha1.WorkloadSnapshot) error {
	if in.Resolution.WorkloadCandidates == nil || in.ResourceFlavors == nil ||
		in.AdmissionChecks == nil || in.Pods == nil || in.Events == nil {
		return errors.New("snapshot required arrays must not be null")
	}
	if in.Job != nil {
		if in.Job.Conditions == nil {
			return errors.New("job conditions must not be null")
		}
		if err := validateSchedulingSlices("job podTemplate", in.Job.PodTemplate); err != nil {
			return err
		}
	}
	if in.Workload != nil {
		if in.Workload.Owners == nil || in.Workload.PodSets == nil || in.Workload.Conditions == nil ||
			in.Workload.Assignments == nil || in.Workload.AdmissionChecks == nil {
			return errors.New("workload required arrays must not be null")
		}
		for _, assignment := range in.Workload.Assignments {
			if assignment.Flavors == nil || assignment.ResourceUsage == nil {
				return errors.New("workload assignment arrays must not be null")
			}
		}
		for _, podSet := range in.Workload.PodSets {
			if err := validateSchedulingSlices("workload podSet scheduling", podSet.Scheduling); err != nil {
				return err
			}
		}
		for _, check := range in.Workload.AdmissionChecks {
			if check.PodSetNames == nil {
				return errors.New("workload admission-check podSetNames must not be null")
			}
		}
	}
	if in.LocalQueue != nil && (in.LocalQueue.Conditions == nil || in.LocalQueue.Reservations == nil) {
		return errors.New("localQueue required arrays must not be null")
	}
	if in.ClusterQueue != nil {
		if in.ClusterQueue.Conditions == nil || in.ClusterQueue.AdmissionChecks == nil || in.ClusterQueue.Quotas == nil {
			return errors.New("clusterQueue required arrays must not be null")
		}
		for _, quota := range in.ClusterQueue.Quotas {
			if quota.Resources == nil {
				return errors.New("clusterQueue quota resources must not be null")
			}
		}
	}
	for _, flavor := range in.ResourceFlavors {
		if flavor.NodeLabels == nil || flavor.NodeTaints == nil || flavor.Tolerations == nil {
			return errors.New("resourceFlavor required arrays must not be null")
		}
	}
	for _, check := range in.AdmissionChecks {
		if check.Conditions == nil {
			return errors.New("admissionCheck conditions must not be null")
		}
	}
	for _, pod := range in.Pods {
		if pod.Owners == nil || pod.ContainerStatuses == nil {
			return errors.New("pod required arrays must not be null")
		}
		if err := validateSchedulingSlices("pod scheduling", pod.Scheduling); err != nil {
			return err
		}
	}
	return nil
}

func validateSchedulingSlices(name string, spec v1alpha1.SchedulingSpec) error {
	if spec.NodeSelector == nil || spec.Tolerations == nil || spec.TopologySpread == nil || spec.Containers == nil {
		return fmt.Errorf("%s required arrays must not be null", name)
	}
	for _, container := range spec.Containers {
		if container.Requests == nil || container.Limits == nil {
			return fmt.Errorf("%s container resource arrays must not be null", name)
		}
	}
	return nil
}

func sameReference(a, b v1alpha1.ObjectReference) bool {
	return a.APIVersion == b.APIVersion && a.Kind == b.Kind &&
		a.Namespace == b.Namespace && a.Name == b.Name && a.UID == b.UID
}
