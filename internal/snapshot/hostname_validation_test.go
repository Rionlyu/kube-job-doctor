package snapshot

import (
	"bytes"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

const testHostnameMarker = "redacted:sha256:0123456789abcdef"

func TestSealRejectsRawHostnameValuesAtEverySnapshotLocation(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		edit func(*v1alpha1.WorkloadSnapshot)
	}{
		{
			name: "Job Pod template",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Job.PodTemplate.NodeSelector = rawHostnameSelector()
			},
		},
		{
			name: "Workload PodSet",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				addTestWorkload(snapshot)
				snapshot.Workload.PodSets = []v1alpha1.PodSetSummary{{
					Name: "main", Count: 1,
					Scheduling: v1alpha1.SchedulingSpec{NodeSelector: rawHostnameSelector()},
				}}
			},
		},
		{
			name: "Pod scheduling",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Resolution.PodsState = v1alpha1.ResolutionFound
				snapshot.Pods = []v1alpha1.Pod{{
					Reference: v1alpha1.ObjectReference{
						APIVersion: "v1", Kind: "Pod", Namespace: "research", Name: "train-42-pod",
					},
					Scheduling: v1alpha1.SchedulingSpec{NodeSelector: rawHostnameSelector()},
				}}
			},
		},
		{
			name: "ResourceFlavor node label",
			edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
				snapshot.Resolution.ResourceFlavorsState = v1alpha1.ResolutionFound
				snapshot.ResourceFlavors = []v1alpha1.ResourceFlavor{{
					Reference: v1alpha1.ObjectReference{
						APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ResourceFlavor", Name: "host-a",
					},
					NodeLabels: rawHostnameSelector(),
				}}
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := testSnapshot()
			test.edit(&snapshot)
			if _, err := Seal(snapshot); err == nil || !strings.Contains(err.Error(), "hostname keys") {
				t.Fatalf("Seal() error = %v, want hostname redaction error", err)
			}
		})
	}
}

func TestSealAcceptsHostnameMarkersAndOrdinaryLabelValues(t *testing.T) {
	t.Parallel()

	snapshot := testSnapshot()
	snapshot.Job.PodTemplate.NodeSelector = []v1alpha1.KeyValue{
		{Key: "kubernetes.io/hostname", Value: testHostnameMarker},
		{Key: "topology.kubernetes.io/zone", Value: "zone-a"},
	}
	snapshot.Resolution.ResourceFlavorsState = v1alpha1.ResolutionFound
	snapshot.ResourceFlavors = []v1alpha1.ResourceFlavor{{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ResourceFlavor", Name: "host-a",
		},
		NodeLabels: []v1alpha1.KeyValue{{Key: "example.com/HOSTNAME", Value: testHostnameMarker}},
	}}
	if _, err := Seal(snapshot); err != nil {
		t.Fatalf("Seal() rejected sanitized hostname values: %v", err)
	}
}

func TestDecodeRejectsRawHostnameValueBeforeDigestVerification(t *testing.T) {
	t.Parallel()

	snapshot := testSnapshot()
	snapshot.Job.PodTemplate.NodeSelector = []v1alpha1.KeyValue{{
		Key: "kubernetes.io/hostname", Value: testHostnameMarker,
	}}
	sealed, err := Seal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}
	data = bytes.Replace(data, []byte(testHostnameMarker), []byte("private-worker-42.internal"), 1)

	if _, err := Decode(bytes.NewReader(data)); err == nil || !strings.Contains(err.Error(), "hostname keys") {
		t.Fatalf("Decode() error = %v, want hostname redaction error", err)
	}
}

func rawHostnameSelector() []v1alpha1.KeyValue {
	return []v1alpha1.KeyValue{{Key: "kubernetes.io/hostname", Value: "private-worker-42.internal"}}
}
