package lineage

import (
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

func TestResolveWorkloadVerifiesOwnerAndFallsBack(t *testing.T) {
	job := testJob()
	forged := testWorkload("forged", "other-uid")
	valid := testWorkload("valid", job.UID)

	got := ResolveWorkload(job, []kueuev1beta2.Workload{forged}, []kueuev1beta2.Workload{valid})
	if got.State != v1alpha1.ResolutionFound || got.Workload == nil || got.Workload.Name != "valid" {
		t.Fatalf("ResolveWorkload() = %#v", got)
	}
}

func TestResolveWorkloadLabelResultPrecedesFallback(t *testing.T) {
	job := testJob()
	label := testWorkload("from-label", job.UID)
	fallback := testWorkload("from-fallback", job.UID)
	got := ResolveWorkload(job, []kueuev1beta2.Workload{label}, []kueuev1beta2.Workload{fallback})
	if got.Workload == nil || got.Workload.Name != "from-label" {
		t.Fatalf("ResolveWorkload() = %#v", got)
	}
}

func TestResolveWorkloadAbsentAndAmbiguous(t *testing.T) {
	job := testJob()
	absent := ResolveWorkload(job, nil, nil)
	if absent.State != v1alpha1.ResolutionAbsent || absent.Workload != nil || absent.Candidates == nil {
		t.Fatalf("absent = %#v", absent)
	}

	first := testWorkload("zeta", job.UID)
	second := testWorkload("alpha", job.UID)
	got := ResolveWorkload(job, []kueuev1beta2.Workload{first, second}, nil)
	if got.State != v1alpha1.ResolutionAmbiguous || got.Workload != nil || len(got.Candidates) != 2 {
		t.Fatalf("ambiguous = %#v", got)
	}
	if got.Candidates[0].Name != "alpha" || got.Candidates[1].Name != "zeta" {
		t.Fatalf("candidate order = %#v", got.Candidates)
	}
}

func TestResolvePodsVerifiesOwnerAndSorts(t *testing.T) {
	job := testJob()
	controller := true
	pods := []corev1.Pod{
		{ObjectMeta: metav1.ObjectMeta{Name: "zeta", Namespace: job.Namespace, UID: "z", OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: job.UID, Controller: &controller}}}},
		{ObjectMeta: metav1.ObjectMeta{Name: "forged", Namespace: job.Namespace, UID: "f", OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: "other", Controller: &controller}}}},
		{ObjectMeta: metav1.ObjectMeta{Name: "alpha", Namespace: job.Namespace, UID: "a", OwnerReferences: []metav1.OwnerReference{{APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: job.UID, Controller: &controller}}}},
	}
	got := ResolvePods(job, pods)
	if len(got) != 2 || got[0].Name != "alpha" || got[1].Name != "zeta" {
		t.Fatalf("ResolvePods() = %#v", got)
	}
}

func TestResolveJobOwner(t *testing.T) {
	controller := true
	tests := []struct {
		name  string
		owner *metav1.OwnerReference
		state v1alpha1.ResolutionState
	}{
		{"none", nil, v1alpha1.ResolutionAbsent},
		{"job", &metav1.OwnerReference{APIVersion: "batch/v1", Kind: "Job", Name: "train", Controller: &controller}, v1alpha1.ResolutionFound},
		{"unsupported", &metav1.OwnerReference{APIVersion: "example/v1", Kind: "Other", Name: "train", Controller: &controller}, v1alpha1.ResolutionUnsupported},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			workload := &kueuev1beta2.Workload{}
			if test.owner != nil {
				workload.OwnerReferences = []metav1.OwnerReference{*test.owner}
			}
			_, got := ResolveJobOwner(workload)
			if got != test.state {
				t.Fatalf("ResolveJobOwner() state = %q, want %q", got, test.state)
			}
		})
	}
}

func TestResolveQueueName(t *testing.T) {
	job := testJob()
	job.Labels = map[string]string{QueueNameLabel: "job-queue"}
	workload := testWorkload("wl", job.UID)
	workload.Spec.QueueName = "workload-queue"

	tests := []struct {
		name          string
		workload      *kueuev1beta2.Workload
		job           *batchv1.Job
		defaultExists bool
		wantName      string
		wantSource    v1alpha1.QueueNameSource
	}{
		{"workload", &workload, job, true, "workload-queue", v1alpha1.QueueNameSourceWorkload},
		{"job label", nil, job, true, "job-queue", v1alpha1.QueueNameSourceJobLabel},
		{"default", nil, &batchv1.Job{}, true, "default", v1alpha1.QueueNameSourceDefault},
		{"missing", nil, &batchv1.Job{}, false, "", v1alpha1.QueueNameSourceNone},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			name, source := ResolveQueueName(test.workload, test.job, test.defaultExists)
			if name != test.wantName || source != test.wantSource {
				t.Fatalf("ResolveQueueName() = %q, %q", name, source)
			}
		})
	}

	emptyWorkload := workload.DeepCopy()
	emptyWorkload.Spec.QueueName = ""
	if name, source := ResolveQueueName(emptyWorkload, job, true); name != "" || source != v1alpha1.QueueNameSourceNone {
		t.Fatalf("empty Workload queue fell through: %q, %q", name, source)
	}
}

func testJob() *batchv1.Job {
	return &batchv1.Job{ObjectMeta: metav1.ObjectMeta{Name: "train", Namespace: "research", UID: types.UID("job-uid")}}
}

func testWorkload(name string, ownerUID types.UID) kueuev1beta2.Workload {
	controller := true
	return kueuev1beta2.Workload{ObjectMeta: metav1.ObjectMeta{
		Name:      name,
		Namespace: "research",
		UID:       types.UID(name + "-uid"),
		OwnerReferences: []metav1.OwnerReference{{
			APIVersion: "batch/v1",
			Kind:       "Job",
			Name:       "train",
			UID:        ownerUID,
			Controller: &controller,
		}},
	}}
}
