package lineage

import (
	"cmp"
	"slices"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

const (
	// JobUIDLabel is Kueue's Job-to-Workload lookup label.
	JobUIDLabel = "kueue.x-k8s.io/job-uid"
	// QueueNameLabel is the Kueue queue label used on Jobs.
	QueueNameLabel = "kueue.x-k8s.io/queue-name"
	// JobControllerUIDLabel is the Kubernetes Job-to-Pod lookup label.
	JobControllerUIDLabel = "batch.kubernetes.io/controller-uid"
)

// WorkloadResolution is a UID-verified Workload lookup result.
type WorkloadResolution struct {
	State      v1alpha1.ResolutionState
	Workload   *kueuev1beta2.Workload
	Candidates []v1alpha1.ObjectReference
}

// ResolveWorkload checks label-query results first and uses fallback results
// only when the label query contains no valid owner match.
func ResolveWorkload(
	job *batchv1.Job,
	labelCandidates []kueuev1beta2.Workload,
	fallbackCandidates []kueuev1beta2.Workload,
) WorkloadResolution {
	if valid := validWorkloads(job, labelCandidates); len(valid) != 0 {
		return workloadResult(valid)
	}
	return workloadResult(validWorkloads(job, fallbackCandidates))
}

func workloadResult(valid []kueuev1beta2.Workload) WorkloadResolution {
	switch len(valid) {
	case 0:
		return WorkloadResolution{State: v1alpha1.ResolutionAbsent, Candidates: []v1alpha1.ObjectReference{}}
	case 1:
		return WorkloadResolution{
			State:      v1alpha1.ResolutionFound,
			Workload:   valid[0].DeepCopy(),
			Candidates: []v1alpha1.ObjectReference{},
		}
	default:
		refs := make([]v1alpha1.ObjectReference, 0, len(valid))
		for i := range valid {
			refs = append(refs, workloadReference(&valid[i]))
		}
		return WorkloadResolution{
			State:      v1alpha1.ResolutionAmbiguous,
			Candidates: refs,
		}
	}
}

func validWorkloads(job *batchv1.Job, candidates []kueuev1beta2.Workload) []kueuev1beta2.Workload {
	valid := make([]kueuev1beta2.Workload, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for i := range candidates {
		candidate := &candidates[i]
		if candidate.Namespace != job.Namespace || !hasJobController(candidate.OwnerReferences, job) {
			continue
		}
		key := objectKey(candidate.Namespace, candidate.Name, candidate.UID)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		valid = append(valid, *candidate.DeepCopy())
	}
	slices.SortFunc(valid, func(a, b kueuev1beta2.Workload) int {
		return compareMeta(a.ObjectMeta, b.ObjectMeta)
	})
	return valid
}

// ResolvePods filters forged or stale label matches by namespace and
// controller-owner identity, then returns deterministic deep copies.
func ResolvePods(job *batchv1.Job, candidates []corev1.Pod) []corev1.Pod {
	valid := make([]corev1.Pod, 0, len(candidates))
	seen := make(map[string]struct{}, len(candidates))
	for i := range candidates {
		candidate := &candidates[i]
		if candidate.Namespace != job.Namespace || !hasJobController(candidate.OwnerReferences, job) {
			continue
		}
		key := objectKey(candidate.Namespace, candidate.Name, candidate.UID)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		valid = append(valid, *candidate.DeepCopy())
	}
	slices.SortFunc(valid, func(a, b corev1.Pod) int {
		return compareMeta(a.ObjectMeta, b.ObjectMeta)
	})
	return valid
}

// ResolveJobOwner classifies the controller owner of a Workload. It does not
// follow unsupported owners.
func ResolveJobOwner(workload *kueuev1beta2.Workload) (metav1.OwnerReference, v1alpha1.ResolutionState) {
	controllers := make([]metav1.OwnerReference, 0, 1)
	for _, owner := range workload.OwnerReferences {
		if owner.Controller != nil && *owner.Controller {
			controllers = append(controllers, owner)
		}
	}
	if len(controllers) == 0 {
		return metav1.OwnerReference{}, v1alpha1.ResolutionAbsent
	}
	if len(controllers) > 1 {
		return metav1.OwnerReference{}, v1alpha1.ResolutionAmbiguous
	}
	owner := controllers[0]
	if owner.APIVersion != "batch/v1" || owner.Kind != "Job" || owner.Name == "" {
		return owner, v1alpha1.ResolutionUnsupported
	}
	return owner, v1alpha1.ResolutionFound
}

// ResolveQueueName follows the v0.1 queue-name precedence. The default queue is
// selected only after the caller has observed LocalQueue/default.
func ResolveQueueName(
	workload *kueuev1beta2.Workload,
	job *batchv1.Job,
	defaultLocalQueueExists bool,
) (string, v1alpha1.QueueNameSource) {
	if workload != nil {
		if workload.Spec.QueueName != "" {
			return string(workload.Spec.QueueName), v1alpha1.QueueNameSourceWorkload
		}
		return "", v1alpha1.QueueNameSourceNone
	}
	if job != nil {
		if name := job.Labels[QueueNameLabel]; name != "" {
			return name, v1alpha1.QueueNameSourceJobLabel
		}
	}
	if defaultLocalQueueExists {
		return "default", v1alpha1.QueueNameSourceDefault
	}
	return "", v1alpha1.QueueNameSourceNone
}

func hasJobController(owners []metav1.OwnerReference, job *batchv1.Job) bool {
	for _, owner := range owners {
		if owner.Controller != nil && *owner.Controller &&
			owner.APIVersion == "batch/v1" &&
			owner.Kind == "Job" &&
			owner.Name == job.Name &&
			owner.UID == job.UID {
			return true
		}
	}
	return false
}

func workloadReference(workload *kueuev1beta2.Workload) v1alpha1.ObjectReference {
	return v1alpha1.ObjectReference{
		APIVersion: "kueue.x-k8s.io/v1beta2",
		Kind:       "Workload",
		Namespace:  workload.Namespace,
		Name:       workload.Name,
		UID:        string(workload.UID),
	}
}

func objectKey(namespace, name string, uid types.UID) string {
	if uid != "" {
		return string(uid)
	}
	return namespace + "\x00" + name
}

func compareMeta(a, b metav1.ObjectMeta) int {
	return cmp.Or(
		cmp.Compare(a.Namespace, b.Namespace),
		cmp.Compare(a.Name, b.Name),
		cmp.Compare(string(a.UID), string(b.UID)),
	)
}
