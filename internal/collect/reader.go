package collect

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	apiVersion "k8s.io/apimachinery/pkg/version"
	"k8s.io/client-go/kubernetes"
	"k8s.io/client-go/rest"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
	kueueclientset "sigs.k8s.io/kueue/client-go/clientset/versioned"
)

const kueueGroupVersion = "kueue.x-k8s.io/v1beta2"

// Reader is the complete cluster-access surface available to Collector.
// Every method is read-only.
type Reader interface {
	CheckKueueAPI(context.Context) error
	ServerVersion(context.Context) (string, error)
	GetJob(context.Context, string, string) (*batchv1.Job, error)
	ListPods(context.Context, string, string) ([]corev1.Pod, error)
	ListEvents(context.Context, string, string) ([]corev1.Event, error)
	GetWorkload(context.Context, string, string) (*kueuev1beta2.Workload, error)
	ListWorkloads(context.Context, string, string) ([]kueuev1beta2.Workload, error)
	GetLocalQueue(context.Context, string, string) (*kueuev1beta2.LocalQueue, error)
	GetClusterQueue(context.Context, string) (*kueuev1beta2.ClusterQueue, error)
	GetResourceFlavor(context.Context, string) (*kueuev1beta2.ResourceFlavor, error)
	GetAdmissionCheck(context.Context, string) (*kueuev1beta2.AdmissionCheck, error)
}

type clientReader struct {
	kube     kubernetes.Interface
	kueue    kueueclientset.Interface
	metadata serverMetadataReader
}

type serverMetadataReader interface {
	ServerResourcesForGroupVersion(context.Context, string) (*metav1.APIResourceList, error)
	ServerVersion(context.Context) (string, error)
}

type restServerMetadataReader struct {
	client rest.Interface
}

// NewReader creates typed Kubernetes and Kueue clients. The returned value
// exposes only the read-only Reader interface.
func NewReader(config *rest.Config, toolVersion string) (Reader, error) {
	if config == nil {
		return nil, errors.New("Kubernetes REST config is required")
	}
	copyConfig := rest.CopyConfig(config)
	copyConfig.UserAgent = "queueflight/" + toolVersion
	kube, err := kubernetes.NewForConfig(copyConfig)
	if err != nil {
		return nil, fmt.Errorf("create Kubernetes client: %w", err)
	}
	kueue, err := kueueclientset.NewForConfig(copyConfig)
	if err != nil {
		return nil, fmt.Errorf("create Kueue client: %w", err)
	}
	return &clientReader{
		kube:     kube,
		kueue:    kueue,
		metadata: &restServerMetadataReader{client: kube.Discovery().RESTClient()},
	}, nil
}

func (r *clientReader) CheckKueueAPI(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	resources, err := r.metadata.ServerResourcesForGroupVersion(ctx, kueueGroupVersion)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return classify("discover", kueueGroupVersion, err)
		}
		if apierrors.IsForbidden(err) || apierrors.IsUnauthorized(err) {
			return classifyRead(
				"discover", kueueGroupVersion,
				"workloads.kueue.x-k8s.io", "", err,
			)
		}
		return apiUnavailable(fmt.Errorf("query API discovery: %w", err))
	}
	required := []string{"workloads", "localqueues", "clusterqueues", "resourceflavors", "admissionchecks"}
	found := make(map[string]bool, len(required))
	for _, resource := range resources.APIResources {
		found[resource.Name] = true
	}
	for _, name := range required {
		if !found[name] {
			return apiUnavailable(fmt.Errorf("required resource %s is absent", name))
		}
	}
	return ctx.Err()
}

func (r *clientReader) ServerVersion(ctx context.Context) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return r.metadata.ServerVersion(ctx)
}

func (r *restServerMetadataReader) ServerResourcesForGroupVersion(
	ctx context.Context,
	groupVersion string,
) (*metav1.APIResourceList, error) {
	if groupVersion != kueueGroupVersion {
		return nil, fmt.Errorf("unsupported discovery group version %q", groupVersion)
	}
	var resources metav1.APIResourceList
	if err := r.getJSON(ctx, "/apis/kueue.x-k8s.io/v1beta2", &resources); err != nil {
		return nil, err
	}
	return &resources, nil
}

func (r *restServerMetadataReader) ServerVersion(ctx context.Context) (string, error) {
	var info apiVersion.Info
	if err := r.getJSON(ctx, "/version", &info); err != nil {
		return "", err
	}
	return info.GitVersion, nil
}

func (r *restServerMetadataReader) getJSON(ctx context.Context, path string, output any) error {
	if r == nil || r.client == nil {
		return errors.New("Kubernetes metadata REST client is required")
	}
	data, err := r.client.Get().AbsPath(path).SetHeader("Accept", "application/json").Do(ctx).Raw()
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, output); err != nil {
		return fmt.Errorf("decode Kubernetes metadata response from %s: %w", path, err)
	}
	return nil
}

func (r *clientReader) GetJob(ctx context.Context, namespace, name string) (*batchv1.Job, error) {
	return r.kube.BatchV1().Jobs(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (r *clientReader) ListPods(ctx context.Context, namespace, selector string) ([]corev1.Pod, error) {
	list, err := r.kube.CoreV1().Pods(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (r *clientReader) ListEvents(ctx context.Context, namespace, fieldSelector string) ([]corev1.Event, error) {
	list, err := r.kube.CoreV1().Events(namespace).List(ctx, metav1.ListOptions{FieldSelector: fieldSelector})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (r *clientReader) GetWorkload(ctx context.Context, namespace, name string) (*kueuev1beta2.Workload, error) {
	return r.kueue.KueueV1beta2().Workloads(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (r *clientReader) ListWorkloads(ctx context.Context, namespace, selector string) ([]kueuev1beta2.Workload, error) {
	list, err := r.kueue.KueueV1beta2().Workloads(namespace).List(ctx, metav1.ListOptions{LabelSelector: selector})
	if err != nil {
		return nil, err
	}
	return list.Items, nil
}

func (r *clientReader) GetLocalQueue(ctx context.Context, namespace, name string) (*kueuev1beta2.LocalQueue, error) {
	return r.kueue.KueueV1beta2().LocalQueues(namespace).Get(ctx, name, metav1.GetOptions{})
}

func (r *clientReader) GetClusterQueue(ctx context.Context, name string) (*kueuev1beta2.ClusterQueue, error) {
	return r.kueue.KueueV1beta2().ClusterQueues().Get(ctx, name, metav1.GetOptions{})
}

func (r *clientReader) GetResourceFlavor(ctx context.Context, name string) (*kueuev1beta2.ResourceFlavor, error) {
	return r.kueue.KueueV1beta2().ResourceFlavors().Get(ctx, name, metav1.GetOptions{})
}

func (r *clientReader) GetAdmissionCheck(ctx context.Context, name string) (*kueuev1beta2.AdmissionCheck, error) {
	return r.kueue.KueueV1beta2().AdmissionChecks().Get(ctx, name, metav1.GetOptions{})
}
