package collect

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/fields"
	"k8s.io/apimachinery/pkg/labels"
	"k8s.io/apimachinery/pkg/types"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

// Options controls snapshot metadata and privacy behavior.
type Options struct {
	Namespace           string
	ContextMarker       string
	ToolVersion         string
	RedactEventMessages bool
}

// Collector performs sequential, read-only live collection.
type Collector struct {
	reader Reader
	now    func() time.Time
}

// New constructs a Collector with an injectable clock.
func New(reader Reader, now func() time.Time) (*Collector, error) {
	if reader == nil {
		return nil, errors.New("collector reader is required")
	}
	if now == nil {
		return nil, errors.New("collector clock is required")
	}
	return &Collector{reader: reader, now: now}, nil
}

type objects struct {
	job             *batchv1.Job
	workload        *kueuev1beta2.Workload
	localQueue      *kueuev1beta2.LocalQueue
	clusterQueue    *kueuev1beta2.ClusterQueue
	resourceFlavors []*kueuev1beta2.ResourceFlavor
	admissionChecks []*kueuev1beta2.AdmissionCheck
	pods            []corev1.Pod
	events          []corev1.Event
}

// Collect resolves one supported subject and returns the exact sealed,
// sanitized snapshot to diagnose.
func (c *Collector) Collect(
	ctx context.Context,
	subject lineage.Subject,
	opts Options,
) (v1alpha1.WorkloadSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return v1alpha1.WorkloadSnapshot{}, classify("collect", subject.String(), err)
	}
	if opts.Namespace == "" {
		return v1alpha1.WorkloadSnapshot{}, errors.New("collection namespace is required")
	}
	if opts.ToolVersion == "" {
		return v1alpha1.WorkloadSnapshot{}, errors.New("tool version is required")
	}
	if err := c.reader.CheckKueueAPI(ctx); err != nil {
		var collectionError *Error
		if errors.As(err, &collectionError) {
			return v1alpha1.WorkloadSnapshot{}, err
		}
		return v1alpha1.WorkloadSnapshot{}, classify("discover", kueueGroupVersion, err)
	}

	serverVersion, err := c.reader.ServerVersion(ctx)
	if err != nil && (errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return v1alpha1.WorkloadSnapshot{}, classify("discover", "Kubernetes server version", err)
	}

	out := v1alpha1.WorkloadSnapshot{
		APIVersion:              v1alpha1.APIVersion,
		Kind:                    v1alpha1.SnapshotKind,
		SchemaVersion:           v1alpha1.SchemaVersion,
		ToolVersion:             opts.ToolVersion,
		CollectionTime:          c.now().UTC().Format(time.RFC3339Nano),
		SourceContext:           safeContextMarker(opts.ContextMarker),
		KubernetesServerVersion: serverVersion,
		KueueAPIVersion:         kueueGroupVersion,
		DigestAlgorithm:         v1alpha1.DigestAlgorithmSHA256,
		Resolution: v1alpha1.CollectionResolution{
			JobOwnerState:        v1alpha1.ResolutionNotCollected,
			WorkloadState:        v1alpha1.ResolutionNotCollected,
			WorkloadCandidates:   []v1alpha1.ObjectReference{},
			QueueNameSource:      v1alpha1.QueueNameSourceNone,
			LocalQueueState:      v1alpha1.ResolutionNotCollected,
			ClusterQueueState:    v1alpha1.ResolutionNotCollected,
			ResourceFlavorsState: v1alpha1.ResolutionNotCollected,
			AdmissionChecksState: v1alpha1.ResolutionNotCollected,
			PodsState:            v1alpha1.ResolutionNotCollected,
			EventsState:          v1alpha1.ResolutionNotCollected,
		},
		ResourceFlavors: []v1alpha1.ResourceFlavor{},
		AdmissionChecks: []v1alpha1.AdmissionCheck{},
		Pods:            []v1alpha1.Pod{},
		Events:          []v1alpha1.Event{},
	}
	var collected objects
	switch subject.Kind {
	case "Job":
		if err := c.collectJobSubject(ctx, subject, opts.Namespace, &out, &collected); err != nil {
			return v1alpha1.WorkloadSnapshot{}, err
		}
	case "Workload":
		if err := c.collectWorkloadSubject(ctx, subject, opts.Namespace, &out, &collected); err != nil {
			return v1alpha1.WorkloadSnapshot{}, err
		}
	default:
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("unsupported normalized subject kind %q", subject.Kind)
	}

	if err := c.collectQueues(ctx, &out, &collected); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	if err := c.collectPods(ctx, &out, &collected); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	if err := c.collectEvents(ctx, opts.Namespace, &out, &collected); err != nil {
		return v1alpha1.WorkloadSnapshot{}, err
	}
	if err := ctx.Err(); err != nil {
		return v1alpha1.WorkloadSnapshot{}, classify("collect", subject.String(), err)
	}

	convertObjects(&out, collected, opts.RedactEventMessages)
	sealed, err := snapshotio.Seal(out)
	if err != nil {
		return v1alpha1.WorkloadSnapshot{}, fmt.Errorf("seal collected snapshot: %w", err)
	}
	return sealed, nil
}

func (c *Collector) collectJobSubject(
	ctx context.Context,
	subject lineage.Subject,
	namespace string,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	job, err := c.reader.GetJob(ctx, namespace, subject.Name)
	if err != nil {
		return classifyRead("get", "Job "+namespace+"/"+subject.Name, "jobs.batch", namespace, err)
	}
	collected.job = job
	out.Subject = objectReference("batch/v1", "Job", job.ObjectMeta)
	out.Resolution.JobOwnerState = v1alpha1.ResolutionFound

	selector := labels.Set{lineage.JobUIDLabel: string(job.UID)}.AsSelector().String()
	labelCandidates, err := c.reader.ListWorkloads(ctx, namespace, selector)
	if err != nil {
		return classifyRead(
			"list", "Workloads for Job "+namespace+"/"+job.Name,
			"workloads.kueue.x-k8s.io", namespace, err,
		)
	}
	resolution := lineage.ResolveWorkload(job, labelCandidates, nil)
	if resolution.State == v1alpha1.ResolutionAbsent {
		fallback, err := c.reader.ListWorkloads(ctx, namespace, "")
		if err != nil {
			return classifyRead(
				"list", "Workloads for owner fallback in "+namespace,
				"workloads.kueue.x-k8s.io", namespace, err,
			)
		}
		resolution = lineage.ResolveWorkload(job, nil, fallback)
	}
	out.Resolution.WorkloadState = resolution.State
	out.Resolution.WorkloadCandidates = resolution.Candidates
	collected.workload = resolution.Workload
	return nil
}

func (c *Collector) collectWorkloadSubject(
	ctx context.Context,
	subject lineage.Subject,
	namespace string,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	workload, err := c.reader.GetWorkload(ctx, namespace, subject.Name)
	if err != nil {
		return classifyRead(
			"get", "Workload "+namespace+"/"+subject.Name,
			"workloads.kueue.x-k8s.io", namespace, err,
		)
	}
	collected.workload = workload
	out.Subject = objectReference(kueueGroupVersion, "Workload", workload.ObjectMeta)
	out.Resolution.WorkloadState = v1alpha1.ResolutionFound

	owner, state := lineage.ResolveJobOwner(workload)
	out.Resolution.JobOwnerState = state
	if state != v1alpha1.ResolutionFound || owner.UID == "" {
		if state == v1alpha1.ResolutionFound {
			out.Resolution.JobOwnerState = v1alpha1.ResolutionAbsent
		}
		return nil
	}
	job, err := c.reader.GetJob(ctx, namespace, owner.Name)
	if err != nil {
		if isKubernetesNotFound(err) {
			out.Resolution.JobOwnerState = v1alpha1.ResolutionAbsent
			return nil
		}
		return classifyRead("get", "owner Job "+namespace+"/"+owner.Name, "jobs.batch", namespace, err)
	}
	if job.UID != owner.UID {
		out.Resolution.JobOwnerState = v1alpha1.ResolutionAbsent
		return nil
	}
	collected.job = job
	return nil
}

func (c *Collector) collectQueues(
	ctx context.Context,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	queueName, source := lineage.ResolveQueueName(collected.workload, collected.job, false)
	if queueName == "" && collected.workload == nil && collected.job != nil &&
		collected.job.Labels[lineage.QueueNameLabel] == "" {
		defaultQueue, err := c.reader.GetLocalQueue(ctx, collected.job.Namespace, "default")
		switch {
		case err == nil:
			queueName, source = lineage.ResolveQueueName(nil, collected.job, true)
			collected.localQueue = defaultQueue
			out.Resolution.LocalQueueState = v1alpha1.ResolutionFound
		case isKubernetesNotFound(err):
			out.Resolution.LocalQueueState = v1alpha1.ResolutionAbsent
		default:
			return classifyRead(
				"get", "LocalQueue "+collected.job.Namespace+"/default",
				"localqueues.kueue.x-k8s.io", collected.job.Namespace, err,
			)
		}
	}
	out.Resolution.QueueName = queueName
	out.Resolution.QueueNameSource = source

	if queueName != "" && collected.localQueue == nil {
		namespace := out.Subject.Namespace
		queue, err := c.reader.GetLocalQueue(ctx, namespace, queueName)
		switch {
		case err == nil:
			collected.localQueue = queue
			out.Resolution.LocalQueueState = v1alpha1.ResolutionFound
		case isKubernetesNotFound(err):
			out.Resolution.LocalQueueState = v1alpha1.ResolutionAbsent
		default:
			return classifyRead(
				"get", "LocalQueue "+namespace+"/"+queueName,
				"localqueues.kueue.x-k8s.io", namespace, err,
			)
		}
	}
	if queueName == "" && out.Resolution.LocalQueueState == v1alpha1.ResolutionNotCollected {
		out.Resolution.LocalQueueState = v1alpha1.ResolutionNotCollected
	}

	if collected.localQueue != nil {
		clusterQueueName := string(collected.localQueue.Spec.ClusterQueue)
		if clusterQueueName == "" {
			out.Resolution.ClusterQueueState = v1alpha1.ResolutionAbsent
		} else {
			clusterQueue, err := c.reader.GetClusterQueue(ctx, clusterQueueName)
			switch {
			case err == nil:
				collected.clusterQueue = clusterQueue
				out.Resolution.ClusterQueueState = v1alpha1.ResolutionFound
			case isKubernetesNotFound(err):
				out.Resolution.ClusterQueueState = v1alpha1.ResolutionAbsent
			default:
				return classifyRead(
					"get", "ClusterQueue "+clusterQueueName,
					"clusterqueues.kueue.x-k8s.io", "", err,
				)
			}
		}
	}

	if err := c.collectResourceFlavors(ctx, out, collected); err != nil {
		return err
	}
	return c.collectAdmissionChecks(ctx, out, collected)
}

func (c *Collector) collectResourceFlavors(
	ctx context.Context,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	names := relevantFlavorNames(collected.workload, collected.clusterQueue)
	if len(names) == 0 {
		out.Resolution.ResourceFlavorsState = v1alpha1.ResolutionAbsent
		return nil
	}
	out.Resolution.ResourceFlavorsState = v1alpha1.ResolutionFound
	for _, name := range names {
		flavor, err := c.reader.GetResourceFlavor(ctx, name)
		switch {
		case err == nil:
			collected.resourceFlavors = append(collected.resourceFlavors, flavor)
		case isKubernetesNotFound(err):
			out.Resolution.ResourceFlavorsState = v1alpha1.ResolutionAbsent
		default:
			return classifyRead(
				"get", "ResourceFlavor "+name,
				"resourceflavors.kueue.x-k8s.io", "", err,
			)
		}
	}
	return nil
}

func (c *Collector) collectAdmissionChecks(
	ctx context.Context,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	names := relevantAdmissionCheckNames(collected.workload, collected.clusterQueue)
	if len(names) == 0 {
		out.Resolution.AdmissionChecksState = v1alpha1.ResolutionAbsent
		return nil
	}
	out.Resolution.AdmissionChecksState = v1alpha1.ResolutionFound
	for _, name := range names {
		check, err := c.reader.GetAdmissionCheck(ctx, name)
		switch {
		case err == nil:
			collected.admissionChecks = append(collected.admissionChecks, check)
		case isKubernetesNotFound(err):
			out.Resolution.AdmissionChecksState = v1alpha1.ResolutionAbsent
		default:
			return classifyRead(
				"get", "AdmissionCheck "+name,
				"admissionchecks.kueue.x-k8s.io", "", err,
			)
		}
	}
	return nil
}

func (c *Collector) collectPods(
	ctx context.Context,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	if collected.job == nil {
		out.Resolution.PodsState = v1alpha1.ResolutionNotCollected
		return nil
	}
	selector := labels.Set{lineage.JobControllerUIDLabel: string(collected.job.UID)}.AsSelector().String()
	candidates, err := c.reader.ListPods(ctx, collected.job.Namespace, selector)
	if err != nil {
		return classifyRead(
			"list", "Pods for Job "+collected.job.Namespace+"/"+collected.job.Name,
			"pods", collected.job.Namespace, err,
		)
	}
	collected.pods = lineage.ResolvePods(collected.job, candidates)
	if len(collected.pods) == 0 {
		out.Resolution.PodsState = v1alpha1.ResolutionAbsent
	} else {
		out.Resolution.PodsState = v1alpha1.ResolutionFound
	}
	return nil
}

func (c *Collector) collectEvents(
	ctx context.Context,
	namespace string,
	out *v1alpha1.WorkloadSnapshot,
	collected *objects,
) error {
	uids := make([]types.UID, 0, 2+len(collected.pods))
	if collected.job != nil && collected.job.UID != "" {
		uids = append(uids, collected.job.UID)
	}
	if collected.workload != nil && collected.workload.UID != "" {
		uids = append(uids, collected.workload.UID)
	}
	for i := range collected.pods {
		if collected.pods[i].UID != "" {
			uids = append(uids, collected.pods[i].UID)
		}
	}
	slices.SortFunc(uids, func(a, b types.UID) int { return cmp.Compare(string(a), string(b)) })
	uids = slices.Compact(uids)
	seen := make(map[string]struct{})
	for _, uid := range uids {
		selector := fields.OneTermEqualSelector("involvedObject.uid", string(uid)).String()
		events, err := c.reader.ListEvents(ctx, namespace, selector)
		if err != nil {
			return classifyRead(
				"list", "Events for involvedObject.uid="+string(uid),
				"events", namespace, err,
			)
		}
		for i := range events {
			event := &events[i]
			if event.InvolvedObject.UID != uid || event.Namespace != namespace {
				continue
			}
			key := string(event.UID)
			if key == "" {
				key = event.Namespace + "\x00" + event.Name
			}
			if _, ok := seen[key]; ok {
				continue
			}
			seen[key] = struct{}{}
			collected.events = append(collected.events, *event.DeepCopy())
		}
	}
	if len(collected.events) == 0 {
		out.Resolution.EventsState = v1alpha1.ResolutionAbsent
	} else {
		out.Resolution.EventsState = v1alpha1.ResolutionFound
	}
	return nil
}

func convertObjects(out *v1alpha1.WorkloadSnapshot, collected objects, redactEvents bool) {
	if collected.job != nil {
		job := sanitizeJob(collected.job)
		out.Job = &job
	}
	if collected.workload != nil {
		workload := sanitizeWorkload(collected.workload, collected.job)
		out.Workload = &workload
	}
	if collected.localQueue != nil {
		queue := sanitizeLocalQueue(collected.localQueue)
		out.LocalQueue = &queue
	}
	if collected.clusterQueue != nil {
		queue := sanitizeClusterQueue(collected.clusterQueue)
		out.ClusterQueue = &queue
	}
	for _, flavor := range collected.resourceFlavors {
		out.ResourceFlavors = append(out.ResourceFlavors, sanitizeResourceFlavor(flavor))
	}
	for _, check := range collected.admissionChecks {
		out.AdmissionChecks = append(out.AdmissionChecks, sanitizeAdmissionCheck(check))
	}
	for i := range collected.pods {
		out.Pods = append(out.Pods, sanitizePod(&collected.pods[i], collected.job))
	}
	for i := range collected.events {
		out.Events = append(out.Events, sanitizeEvent(&collected.events[i], redactEvents))
	}
}

func relevantFlavorNames(
	workload *kueuev1beta2.Workload,
	clusterQueue *kueuev1beta2.ClusterQueue,
) []string {
	set := make(map[string]struct{})
	if clusterQueue != nil {
		for _, group := range clusterQueue.Spec.ResourceGroups {
			for _, flavor := range group.Flavors {
				if flavor.Name != "" {
					set[string(flavor.Name)] = struct{}{}
				}
			}
		}
	}
	if workload != nil && workload.Status.Admission != nil {
		for _, assignment := range workload.Status.Admission.PodSetAssignments {
			for _, flavor := range assignment.Flavors {
				if flavor != "" {
					set[string(flavor)] = struct{}{}
				}
			}
		}
	}
	return sortedKeys(set)
}

func relevantAdmissionCheckNames(
	workload *kueuev1beta2.Workload,
	clusterQueue *kueuev1beta2.ClusterQueue,
) []string {
	set := make(map[string]struct{})
	if clusterQueue != nil && clusterQueue.Spec.AdmissionChecksStrategy != nil {
		for _, rule := range clusterQueue.Spec.AdmissionChecksStrategy.AdmissionChecks {
			if rule.Name != "" {
				set[string(rule.Name)] = struct{}{}
			}
		}
	}
	if workload != nil {
		for _, check := range workload.Status.AdmissionChecks {
			if check.Name != "" {
				set[string(check.Name)] = struct{}{}
			}
		}
	}
	return sortedKeys(set)
}

func sortedKeys(set map[string]struct{}) []string {
	out := make([]string, 0, len(set))
	for value := range set {
		out = append(out, value)
	}
	slices.Sort(out)
	return out
}

func isKubernetesNotFound(err error) bool {
	return isKind(classify("get", "", err), ErrorNotFound)
}

func safeContextMarker(value string) string {
	if value == "" {
		return ""
	}
	const prefix = "context:sha256:"
	if len(value) == len(prefix)+16 && value[:len(prefix)] == prefix {
		digest := value[len(prefix):]
		if _, err := hex.DecodeString(digest); err == nil {
			return prefix + strings.ToLower(digest)
		}
	}
	sum := sha256.Sum256([]byte(value))
	return prefix + hex.EncodeToString(sum[:8])
}
