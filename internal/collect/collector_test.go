package collect

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

func TestCollectJobBuildsSealedSanitizedSnapshot(t *testing.T) {
	reader := completeFakeReader()
	collector, err := New(reader, func() time.Time {
		return time.Date(2026, 7, 13, 10, 0, 0, 0, time.FixedZone("CEST", 2*60*60))
	})
	if err != nil {
		t.Fatal(err)
	}
	subject, err := lineage.ParseSubject("job/train-42")
	if err != nil {
		t.Fatal(err)
	}
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace:     "research",
		ContextMarker: "context:sha256:0123456789abcdef",
		ToolVersion:   "v0.1.0-dev",
	})
	if err != nil {
		t.Fatalf("Collect() error = %v", err)
	}
	if err := snapshotio.Verify(got); err != nil {
		t.Fatalf("collected snapshot verification: %v", err)
	}
	if got.CollectionTime != "2026-07-13T08:00:00Z" {
		t.Fatalf("collectionTime = %q", got.CollectionTime)
	}
	if got.Subject.Kind != "Job" || got.Subject.Name != "train-42" {
		t.Fatalf("subject = %#v", got.Subject)
	}
	if got.Resolution.WorkloadState != v1alpha1.ResolutionFound ||
		got.Resolution.LocalQueueState != v1alpha1.ResolutionFound ||
		got.Resolution.ClusterQueueState != v1alpha1.ResolutionFound ||
		got.Resolution.ResourceFlavorsState != v1alpha1.ResolutionFound ||
		got.Resolution.AdmissionChecksState != v1alpha1.ResolutionFound ||
		got.Resolution.PodsState != v1alpha1.ResolutionFound ||
		got.Resolution.EventsState != v1alpha1.ResolutionFound {
		t.Fatalf("resolution = %#v", got.Resolution)
	}
	if got.Workload == nil || len(got.Workload.PodSets) != 1 ||
		len(got.Workload.PodSets[0].Scheduling.Containers) != 1 {
		t.Fatalf("sanitized Workload = %#v", got.Workload)
	}
	if got.Job == nil || got.Job.ManagedBy == nil || *got.Job.ManagedBy != "example.com/job-controller" {
		t.Fatalf("sanitized Job managedBy = %#v", got.Job)
	}
	if got.LocalQueue == nil || got.LocalQueue.Generation != 2 ||
		got.ClusterQueue == nil || got.ClusterQueue.Generation != 3 {
		t.Fatalf("sanitized queue generations local=%#v cluster=%#v", got.LocalQueue, got.ClusterQueue)
	}
	if len(got.ResourceFlavors) != 1 || len(got.AdmissionChecks) != 1 || len(got.Pods) != 1 || len(got.Events) != 1 {
		t.Fatalf("related counts flavors=%d checks=%d pods=%d events=%d",
			len(got.ResourceFlavors), len(got.AdmissionChecks), len(got.Pods), len(got.Events))
	}
	if len(reader.workloadSelectors) != 1 ||
		reader.workloadSelectors[0] != "kueue.x-k8s.io/job-uid=job-uid" {
		t.Fatalf("workload selectors = %#v", reader.workloadSelectors)
	}
	if len(reader.podSelectors) != 1 ||
		reader.podSelectors[0] != "batch.kubernetes.io/controller-uid=job-uid" {
		t.Fatalf("pod selectors = %#v", reader.podSelectors)
	}
	if len(reader.eventSelectors) != 3 {
		t.Fatalf("event selector count = %d, want Job, Workload, and Pod", len(reader.eventSelectors))
	}

	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	encoded := string(data)
	for _, forbidden := range []string{
		"private.registry.example/team/model:secret",
		"TOP_SECRET",
		"--password",
		"secret-command",
		"https://cluster.example",
	} {
		if strings.Contains(encoded, forbidden) {
			t.Fatalf("snapshot leaked %q: %s", forbidden, encoded)
		}
	}
	if !strings.Contains(encoded, "sha256:") {
		t.Fatal("snapshot did not contain an image digest marker")
	}
}

func TestCollectFallsBackAfterForgedWorkloadLabelMatch(t *testing.T) {
	reader := completeFakeReader()
	forged := reader.labelWorkloads[0].DeepCopy()
	forged.Name = "forged"
	forged.UID = "forged-uid"
	forged.OwnerReferences[0].UID = "other-job"
	reader.labelWorkloads = []kueuev1beta2.Workload{*forged}
	reader.fallbackWorkloads = []kueuev1beta2.Workload{*completeFakeReader().labelWorkloads[0].DeepCopy()}

	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("job/train-42")
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace: "research", ToolVersion: "v0.1.0-dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Workload == nil || got.Workload.Reference.Name != "train-42-workload" {
		t.Fatalf("fallback Workload = %#v", got.Workload)
	}
	if len(reader.workloadSelectors) != 2 || reader.workloadSelectors[1] != "" {
		t.Fatalf("workload selector sequence = %#v", reader.workloadSelectors)
	}
}

func TestSanitizersKeepOnlyVerifiedLineageOwner(t *testing.T) {
	reader := completeFakeReader()
	controller := true
	unrelated := metav1.OwnerReference{
		APIVersion: "example.io/v1", Kind: "PrivateOwner", Name: "customer-identifier",
		UID: "unrelated-uid", Controller: &controller,
	}
	reader.workload.OwnerReferences = append(reader.workload.OwnerReferences, unrelated)
	reader.pods[0].OwnerReferences = append(reader.pods[0].OwnerReferences, unrelated)

	workload := sanitizeWorkload(reader.workload, reader.job)
	pod := sanitizePod(&reader.pods[0], reader.job)
	for name, owners := range map[string][]v1alpha1.OwnerReference{
		"workload": workload.Owners,
		"pod":      pod.Owners,
	} {
		if len(owners) != 1 || owners[0].Kind != "Job" || owners[0].UID != "job-uid" {
			t.Fatalf("%s owners = %#v, want only verified Job owner", name, owners)
		}
	}
	if owners := sanitizeWorkload(reader.workload, nil).Owners; len(owners) != 0 {
		t.Fatalf("unverified Workload owners = %#v, want none", owners)
	}
}

func TestCollectUsesDefaultQueueOnlyWhenObserved(t *testing.T) {
	reader := completeFakeReader()
	reader.labelWorkloads = nil
	reader.fallbackWorkloads = nil
	reader.job.Labels = nil
	defaultQueue := reader.localQueues["research/queue-a"].DeepCopy()
	defaultQueue.Name = "default"
	reader.localQueues = map[string]*kueuev1beta2.LocalQueue{"research/default": defaultQueue}

	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("job/train-42")
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace: "research", ToolVersion: "v0.1.0-dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Resolution.WorkloadState != v1alpha1.ResolutionAbsent ||
		got.Resolution.QueueName != "default" ||
		got.Resolution.QueueNameSource != v1alpha1.QueueNameSourceDefault {
		t.Fatalf("resolution = %#v", got.Resolution)
	}
}

func TestCollectWorkloadWithUnsupportedOwnerDoesNotReadJobOrPods(t *testing.T) {
	reader := completeFakeReader()
	controller := true
	reader.workload.OwnerReferences = []metav1.OwnerReference{{
		APIVersion: "example.io/v1", Kind: "OtherJob", Name: "other", UID: "other", Controller: &controller,
	}}
	reader.jobGets = 0
	reader.pods = nil

	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("workload/train-42-workload")
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace: "research", ToolVersion: "v0.1.0-dev",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Resolution.JobOwnerState != v1alpha1.ResolutionUnsupported ||
		got.Resolution.PodsState != v1alpha1.ResolutionNotCollected ||
		got.Job != nil {
		t.Fatalf("unsupported owner result = %#v, Job=%#v", got.Resolution, got.Job)
	}
	if reader.jobGets != 0 || len(reader.podSelectors) != 0 {
		t.Fatalf("unexpected Job/Pod reads: jobs=%d pods=%#v", reader.jobGets, reader.podSelectors)
	}
}

func TestCollectRedactsEventMessages(t *testing.T) {
	reader := completeFakeReader()
	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("job/train-42")
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace: "research", ToolVersion: "v0.1.0-dev", RedactEventMessages: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Events) != 1 || !got.Events[0].MessageRedacted ||
		!strings.HasPrefix(got.Events[0].Message, "redacted:sha256:") ||
		strings.Contains(got.Events[0].Message, "Insufficient") {
		t.Fatalf("redacted Event = %#v", got.Events)
	}
}

func TestCollectNeverSerializesRawContextName(t *testing.T) {
	reader := completeFakeReader()
	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("job/train-42")
	got, err := collector.Collect(context.Background(), subject, Options{
		Namespace: "research", ToolVersion: "v0.1.0-dev", ContextMarker: "private-context-name",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.SourceContext == "private-context-name" || !strings.HasPrefix(got.SourceContext, "context:sha256:") {
		t.Fatalf("unsafe context marker %q", got.SourceContext)
	}
}

func TestSafeContextMarkerNormalizesHexCase(t *testing.T) {
	const upper = "context:sha256:ABCDEF0123456789"
	if got := safeContextMarker(upper); got != "context:sha256:abcdef0123456789" {
		t.Fatalf("safeContextMarker(%q) = %q", upper, got)
	}
}

func TestCollectOperationalErrors(t *testing.T) {
	subject, _ := lineage.ParseSubject("job/missing")
	tests := []struct {
		name string
		edit func(*fakeReader)
		kind ErrorKind
	}{
		{
			name: "subject not found",
			edit: func(r *fakeReader) {
				r.jobError = apierrors.NewNotFound(schema.GroupResource{Group: "batch", Resource: "jobs"}, "missing")
			},
			kind: ErrorNotFound,
		},
		{
			name: "forbidden",
			edit: func(r *fakeReader) {
				r.jobError = apierrors.NewForbidden(schema.GroupResource{Group: "batch", Resource: "jobs"}, "missing", errors.New("denied"))
			},
			kind: ErrorForbidden,
		},
		{
			name: "API unavailable",
			edit: func(r *fakeReader) {
				r.checkError = apiUnavailable(errors.New("v1beta2 missing"))
			},
			kind: ErrorAPIUnavailable,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reader := completeFakeReader()
			test.edit(reader)
			collector, _ := New(reader, fixedNow)
			_, err := collector.Collect(context.Background(), subject, Options{
				Namespace: "research", ToolVersion: "v0.1.0-dev",
			})
			if err == nil || !isKind(err, test.kind) {
				t.Fatalf("Collect() error = %v, want kind %q", err, test.kind)
			}
		})
	}
}

func TestCollectHonorsCanceledContext(t *testing.T) {
	reader := completeFakeReader()
	collector, _ := New(reader, fixedNow)
	subject, _ := lineage.ParseSubject("job/train-42")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := collector.Collect(ctx, subject, Options{Namespace: "research", ToolVersion: "v0.1.0-dev"})
	if err == nil || !isKind(err, ErrorCanceled) {
		t.Fatalf("Collect() error = %v", err)
	}
	if reader.jobGets != 0 {
		t.Fatalf("canceled collection made %d Job reads", reader.jobGets)
	}
}

func fixedNow() time.Time {
	return time.Date(2026, 7, 13, 8, 0, 0, 0, time.UTC)
}

type fakeReader struct {
	checkError        error
	serverVersion     string
	job               *batchv1.Job
	jobError          error
	workload          *kueuev1beta2.Workload
	workloadError     error
	labelWorkloads    []kueuev1beta2.Workload
	fallbackWorkloads []kueuev1beta2.Workload
	workloadListError error
	localQueues       map[string]*kueuev1beta2.LocalQueue
	clusterQueues     map[string]*kueuev1beta2.ClusterQueue
	flavors           map[string]*kueuev1beta2.ResourceFlavor
	checks            map[string]*kueuev1beta2.AdmissionCheck
	pods              []corev1.Pod
	events            []corev1.Event
	workloadSelectors []string
	podSelectors      []string
	eventSelectors    []string
	jobGets           int
}

func completeFakeReader() *fakeReader {
	controller := true
	suspend := true
	managedBy := "example.com/job-controller"
	jobUID := types.UID("job-uid")
	workloadUID := types.UID("workload-uid")
	podUID := types.UID("pod-uid")
	job := &batchv1.Job{
		ObjectMeta: metav1.ObjectMeta{
			Name: "train-42", Namespace: "research", UID: jobUID,
			Generation:        5,
			CreationTimestamp: metav1.NewTime(time.Date(2026, 7, 13, 7, 55, 0, 0, time.UTC)),
			Labels:            map[string]string{lineage.QueueNameLabel: "queue-a"},
		},
		Spec: batchv1.JobSpec{
			Suspend: &suspend, ManagedBy: &managedBy,
			Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
				NodeSelector: map[string]string{"accelerator": "gpu"},
				Containers: []corev1.Container{{
					Name: "trainer", Image: "private.registry.example/team/model:secret",
					Command: []string{"secret-command"}, Args: []string{"--password"},
					Env: []corev1.EnvVar{{Name: "TOP_SECRET", Value: "TOP_SECRET"}},
					Resources: corev1.ResourceRequirements{
						Requests: corev1.ResourceList{"nvidia.com/gpu": resource.MustParse("1")},
					},
				}},
			}},
		},
	}
	workload := &kueuev1beta2.Workload{
		ObjectMeta: metav1.ObjectMeta{
			Name: "train-42-workload", Namespace: "research", UID: workloadUID,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: jobUID, Controller: &controller,
			}},
		},
		Spec: kueuev1beta2.WorkloadSpec{
			QueueName: "queue-a",
			PodSets: []kueuev1beta2.PodSet{{
				Name: "main", Count: 1,
				Template: corev1.PodTemplateSpec{Spec: job.Spec.Template.Spec},
			}},
		},
		Status: kueuev1beta2.WorkloadStatus{
			Conditions: []metav1.Condition{{
				Type: kueuev1beta2.WorkloadQuotaReserved, Status: metav1.ConditionFalse,
				Reason: "WaitingForQuota", Message: "waiting",
			}},
			AdmissionChecks: []kueuev1beta2.AdmissionCheckState{{
				Name: "check-a", State: kueuev1beta2.CheckStatePending, Message: "pending",
			}},
		},
	}
	localQueue := &kueuev1beta2.LocalQueue{
		ObjectMeta: metav1.ObjectMeta{Name: "queue-a", Namespace: "research", UID: "lq-uid", Generation: 2},
		Spec:       kueuev1beta2.LocalQueueSpec{ClusterQueue: "cluster-a"},
		Status: kueuev1beta2.LocalQueueStatus{Conditions: []metav1.Condition{{
			Type: kueuev1beta2.LocalQueueActive, Status: metav1.ConditionTrue, Reason: "Ready",
		}}},
	}
	clusterQueue := &kueuev1beta2.ClusterQueue{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-a", UID: "cq-uid", Generation: 3},
		Spec: kueuev1beta2.ClusterQueueSpec{
			ResourceGroups: []kueuev1beta2.ResourceGroup{{
				CoveredResources: []corev1.ResourceName{"nvidia.com/gpu"},
				Flavors: []kueuev1beta2.FlavorQuotas{{
					Name: "gpu-a",
					Resources: []kueuev1beta2.ResourceQuota{{
						Name: "nvidia.com/gpu", NominalQuota: resource.MustParse("4"),
					}},
				}},
			}},
			AdmissionChecksStrategy: &kueuev1beta2.AdmissionChecksStrategy{
				AdmissionChecks: []kueuev1beta2.AdmissionCheckStrategyRule{{Name: "check-a"}},
			},
		},
		Status: kueuev1beta2.ClusterQueueStatus{Conditions: []metav1.Condition{{
			Type: kueuev1beta2.ClusterQueueActive, Status: metav1.ConditionTrue, Reason: "Ready",
		}}},
	}
	flavor := &kueuev1beta2.ResourceFlavor{
		ObjectMeta: metav1.ObjectMeta{Name: "gpu-a", UID: "flavor-uid"},
		Spec:       kueuev1beta2.ResourceFlavorSpec{NodeLabels: map[string]string{"accelerator": "gpu"}},
	}
	check := &kueuev1beta2.AdmissionCheck{
		ObjectMeta: metav1.ObjectMeta{Name: "check-a", UID: "check-uid"},
		Spec:       kueuev1beta2.AdmissionCheckSpec{ControllerName: "example.io/check"},
		Status: kueuev1beta2.AdmissionCheckStatus{Conditions: []metav1.Condition{{
			Type: kueuev1beta2.AdmissionCheckActive, Status: metav1.ConditionTrue, Reason: "Active",
		}}},
	}
	pod := corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name: "train-42-pod", Namespace: "research", UID: podUID,
			OwnerReferences: []metav1.OwnerReference{{
				APIVersion: "batch/v1", Kind: "Job", Name: job.Name, UID: jobUID, Controller: &controller,
			}},
			Labels: map[string]string{lineage.JobControllerUIDLabel: string(jobUID)},
		},
		Spec: job.Spec.Template.Spec,
		Status: corev1.PodStatus{
			Phase: corev1.PodPending,
			Conditions: []corev1.PodCondition{{
				Type: corev1.PodScheduled, Status: corev1.ConditionFalse, Reason: "Unschedulable",
			}},
		},
	}
	event := corev1.Event{
		ObjectMeta: metav1.ObjectMeta{Name: "failed-scheduling", Namespace: "research", UID: "event-uid"},
		InvolvedObject: corev1.ObjectReference{
			APIVersion: "v1", Kind: "Pod", Namespace: "research", Name: pod.Name, UID: podUID,
		},
		Type: "Warning", Reason: "FailedScheduling",
		Message: "0/4 nodes are available: 4 Insufficient nvidia.com/gpu.",
		Count:   1, LastTimestamp: metav1.NewTime(time.Date(2026, 7, 13, 7, 59, 0, 0, time.UTC)),
	}
	forgedEvent := event.DeepCopy()
	forgedEvent.Name = "forged"
	forgedEvent.UID = "forged-event"
	forgedEvent.InvolvedObject.UID = "different"

	return &fakeReader{
		serverVersion:  "v1.36.1",
		job:            job,
		workload:       workload,
		labelWorkloads: []kueuev1beta2.Workload{*workload.DeepCopy()},
		localQueues:    map[string]*kueuev1beta2.LocalQueue{"research/queue-a": localQueue},
		clusterQueues:  map[string]*kueuev1beta2.ClusterQueue{"cluster-a": clusterQueue},
		flavors:        map[string]*kueuev1beta2.ResourceFlavor{"gpu-a": flavor},
		checks:         map[string]*kueuev1beta2.AdmissionCheck{"check-a": check},
		pods:           []corev1.Pod{pod},
		events:         []corev1.Event{event, *forgedEvent},
	}
}

func (r *fakeReader) CheckKueueAPI(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return r.checkError
}

func (r *fakeReader) ServerVersion(ctx context.Context) (string, error) {
	return r.serverVersion, ctx.Err()
}

func (r *fakeReader) GetJob(ctx context.Context, _, _ string) (*batchv1.Job, error) {
	r.jobGets++
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.jobError != nil {
		return nil, r.jobError
	}
	if r.job == nil {
		return nil, apierrors.NewNotFound(schema.GroupResource{Group: "batch", Resource: "jobs"}, "")
	}
	return r.job.DeepCopy(), nil
}

func (r *fakeReader) ListPods(ctx context.Context, _ string, selector string) ([]corev1.Pod, error) {
	r.podSelectors = append(r.podSelectors, selector)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]corev1.Pod(nil), r.pods...), nil
}

func (r *fakeReader) ListEvents(ctx context.Context, _ string, selector string) ([]corev1.Event, error) {
	r.eventSelectors = append(r.eventSelectors, selector)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return append([]corev1.Event(nil), r.events...), nil
}

func (r *fakeReader) GetWorkload(ctx context.Context, _, _ string) (*kueuev1beta2.Workload, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.workloadError != nil {
		return nil, r.workloadError
	}
	return r.workload.DeepCopy(), nil
}

func (r *fakeReader) ListWorkloads(ctx context.Context, _ string, selector string) ([]kueuev1beta2.Workload, error) {
	r.workloadSelectors = append(r.workloadSelectors, selector)
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.workloadListError != nil {
		return nil, r.workloadListError
	}
	if selector == "" {
		return append([]kueuev1beta2.Workload(nil), r.fallbackWorkloads...), nil
	}
	return append([]kueuev1beta2.Workload(nil), r.labelWorkloads...), nil
}

func (r *fakeReader) GetLocalQueue(ctx context.Context, namespace, name string) (*kueuev1beta2.LocalQueue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if queue := r.localQueues[namespace+"/"+name]; queue != nil {
		return queue.DeepCopy(), nil
	}
	return nil, apierrors.NewNotFound(schema.GroupResource{Group: "kueue.x-k8s.io", Resource: "localqueues"}, name)
}

func (r *fakeReader) GetClusterQueue(ctx context.Context, name string) (*kueuev1beta2.ClusterQueue, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if queue := r.clusterQueues[name]; queue != nil {
		return queue.DeepCopy(), nil
	}
	return nil, apierrors.NewNotFound(schema.GroupResource{Group: "kueue.x-k8s.io", Resource: "clusterqueues"}, name)
}

func (r *fakeReader) GetResourceFlavor(ctx context.Context, name string) (*kueuev1beta2.ResourceFlavor, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if flavor := r.flavors[name]; flavor != nil {
		return flavor.DeepCopy(), nil
	}
	return nil, apierrors.NewNotFound(schema.GroupResource{Group: "kueue.x-k8s.io", Resource: "resourceflavors"}, name)
}

func (r *fakeReader) GetAdmissionCheck(ctx context.Context, name string) (*kueuev1beta2.AdmissionCheck, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if check := r.checks[name]; check != nil {
		return check.DeepCopy(), nil
	}
	return nil, apierrors.NewNotFound(schema.GroupResource{Group: "kueue.x-k8s.io", Resource: "admissionchecks"}, name)
}
