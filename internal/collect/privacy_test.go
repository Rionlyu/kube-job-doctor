package collect

import (
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	batchv1 "k8s.io/api/batch/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	kueuev1beta2 "sigs.k8s.io/kueue/apis/kueue/v1beta2"
)

func TestSanitizeFreeTextRedactsRecognizableHighRiskData(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		message string
	}{
		{name: "Secret reference", message: `MountVolume failed: secret "customer-db" not found`},
		{name: "ConfigMap reference", message: `config map "private-settings" is unavailable`},
		{name: "hyphenated ConfigMap reference", message: `config-map "private-settings" is unavailable`},
		{name: "private image", message: `Back-off pulling image "registry.corp.example/team/model:private"`},
		{name: "private image shape", message: `runtime rejected harbor.internal/team/model:private`},
		{name: "API URL", message: `request to https://api.internal.example:6443 failed`},
		{name: "IPv4 address", message: `dial 10.24.8.11:6443: connection refused`},
		{name: "DNS endpoint", message: `dial api.internal.example:6443: connection refused`},
		{name: "bare DNS endpoint", message: `upstream endpoint api.internal.example is unavailable`},
		{name: "password", message: `authentication failed for password=hunter2`},
		{name: "bearer token", message: `Authorization: Bearer private-token-value`},
		{name: "whitespace token label", message: `authentication failed using token "private-token-value"`},
		{name: "JSON session token label", message: `controller returned {"sessionToken":"private-token-value"}`},
		{name: "hyphenated service account token label", message: `service-account-token "private-token-value" rejected`},
		{name: "AWS access key", message: `upstream returned AKIAIOSFODNN7EXAMPLE`},
		{name: "JWT", message: `upstream returned eyJhbGciOiJSUzI1NiJ9.eyJzdWIiOiJwcml2YXRlIn0.signature`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, redacted := sanitizeFreeText(test.message, false)
			if !redacted || !strings.HasPrefix(got, "redacted:sha256:") {
				t.Fatalf("sanitizeFreeText() = (%q, %t), want digest redaction", got, redacted)
			}
			if strings.Contains(got, test.message) {
				t.Fatalf("sanitizeFreeText() retained input %q", test.message)
			}
			again, againRedacted := sanitizeFreeText(test.message, false)
			if got != again || redacted != againRedacted {
				t.Fatalf("sanitizeFreeText() is not deterministic: first=(%q, %t), second=(%q, %t)",
					got, redacted, again, againRedacted)
			}
		})
	}
}

func TestSanitizeFreeTextPreservesKnownSafeDiagnostics(t *testing.T) {
	t.Parallel()

	for _, message := range []string{
		"0/4 nodes are available: 4 Insufficient nvidia.com/gpu.",
		"3 node(s) had untolerated taint {dedicated: gpu}",
		"2 node(s) didn't match Pod's node affinity/selector",
		"insufficient unused quota for cpu in flavor default, 1 more needed",
		"insufficient unused quota for nvidia.com/gpu in flavor gpu.example, 1 more needed",
		"0/1 nodes are available: 1 Insufficient example.com/image-processor.",
		"resource registry.example/gpu unavailable in ClusterQueue team",
		"insufficient quota for example.com/secret-accelerator > maximum capacity",
		"admission check is pending",
		"tokenizer plugin is pending",
	} {
		got, redacted := sanitizeFreeText(message, false)
		if redacted || got != message {
			t.Fatalf("sanitizeFreeText(%q) = (%q, %t), want unchanged", message, got, redacted)
		}
	}

	const message = "0/1 nodes are available: 1 Insufficient cpu."
	got, redacted := sanitizeFreeText(message, true)
	if !redacted || !strings.HasPrefix(got, "redacted:sha256:") || strings.Contains(got, "Insufficient") {
		t.Fatalf("forced sanitizeFreeText() = (%q, %t)", got, redacted)
	}

	const mixed = "Insufficient example.com/image-processor; password=private-value"
	got, redacted = sanitizeFreeText(mixed, false)
	if !redacted || !strings.HasPrefix(got, "redacted:sha256:") {
		t.Fatalf("sanitizeFreeText() failed to redact sensitive text adjacent to a resource: (%q, %t)", got, redacted)
	}
}

func TestSanitizersApplyFreeTextPrivacyConsistently(t *testing.T) {
	t.Parallel()

	const sensitive = `controller failed with password="private-value"`
	assertRedacted := func(t *testing.T, field, got string) {
		t.Helper()
		if !strings.HasPrefix(got, "redacted:sha256:") || strings.Contains(got, "private-value") {
			t.Fatalf("%s = %q, want stable redaction marker", field, got)
		}
	}

	jobConditions := sanitizeJobConditions([]batchv1.JobCondition{{Message: sensitive}})
	assertRedacted(t, "Job condition message", jobConditions[0].Message)

	metaConditions := sanitizeMetaConditions([]metav1.Condition{{Message: sensitive}})
	assertRedacted(t, "metav1 condition message", metaConditions[0].Message)

	workload := sanitizeWorkload(&kueuev1beta2.Workload{
		Status: kueuev1beta2.WorkloadStatus{
			AdmissionChecks: []kueuev1beta2.AdmissionCheckState{{Message: sensitive}},
		},
	}, nil)
	assertRedacted(t, "Workload admission-check message", workload.AdmissionChecks[0].Message)

	pod := sanitizePod(&corev1.Pod{
		Status: corev1.PodStatus{
			Conditions: []corev1.PodCondition{{
				Type:    corev1.PodScheduled,
				Message: sensitive,
			}},
			ContainerStatuses: []corev1.ContainerStatus{{
				Name: "trainer",
				State: corev1.ContainerState{
					Waiting: &corev1.ContainerStateWaiting{Message: sensitive},
				},
			}},
		},
	}, nil)
	assertRedacted(t, "PodScheduled condition message", pod.PodScheduled.Message)
	assertRedacted(t, "container waiting message", pod.ContainerStatuses[0].WaitingMessage)

	event := sanitizeEvent(&corev1.Event{Message: sensitive}, false)
	assertRedacted(t, "Event message", event.Message)
	if !event.MessageRedacted {
		t.Fatal("Event targeted redaction was not explicitly marked")
	}
}

func TestSanitizersHashHostnameLabelValues(t *testing.T) {
	t.Parallel()

	const nodeName = "private-worker-42.internal"
	scheduling := sanitizePodSpec(corev1.PodSpec{NodeSelector: map[string]string{
		"kubernetes.io/hostname":      nodeName,
		"topology.kubernetes.io/zone": "zone-a",
	}})
	assertKeyValue(t, scheduling.NodeSelector, "kubernetes.io/hostname", "redacted:sha256:", nodeName)
	assertKeyValue(t, scheduling.NodeSelector, "topology.kubernetes.io/zone", "zone-a", "")

	flavor := sanitizeResourceFlavor(&kueuev1beta2.ResourceFlavor{
		Spec: kueuev1beta2.ResourceFlavorSpec{NodeLabels: map[string]string{
			"kubernetes.io/hostname": nodeName,
			"accelerator":            "gpu",
		}},
	})
	assertKeyValue(t, flavor.NodeLabels, "kubernetes.io/hostname", "redacted:sha256:", nodeName)
	assertKeyValue(t, flavor.NodeLabels, "accelerator", "gpu", "")

	empty := sanitizeNodeLabelValue("kubernetes.io/hostname", "")
	if !strings.HasPrefix(empty, "redacted:sha256:") {
		t.Fatalf("empty hostname value = %q, want digest marker", empty)
	}
}

func assertKeyValue(t *testing.T, values []v1alpha1.KeyValue, key, wantPrefix, forbidden string) {
	t.Helper()
	for _, value := range values {
		if value.Key != key {
			continue
		}
		if !strings.HasPrefix(value.Value, wantPrefix) {
			t.Fatalf("value for %q = %q, want prefix %q", key, value.Value, wantPrefix)
		}
		if forbidden != "" && strings.Contains(value.Value, forbidden) {
			t.Fatalf("value for %q leaked %q", key, forbidden)
		}
		return
	}
	t.Fatalf("missing key %q in %#v", key, values)
}
