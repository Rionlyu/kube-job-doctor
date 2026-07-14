package messageparse

import (
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestParse(t *testing.T) {
	tests := []struct {
		name     string
		message  string
		reason   v1alpha1.ReasonCode
		resource string
		matched  bool
	}{
		{
			name:    "insufficient extended resource",
			message: "0/4 nodes are available: 4 Insufficient nvidia.com/gpu.",
			reason:  v1alpha1.ReasonInsufficientResources, resource: "nvidia.com/gpu", matched: true,
		},
		{
			name:    "unicode case fold before fragment",
			message: "ȺInsufficient cpu.",
			reason:  v1alpha1.ReasonInsufficientResources, resource: "cpu", matched: true,
		},
		{
			name:    "untolerated taint",
			message: "3 node(s) had untolerated taint {dedicated: gpu}",
			reason:  v1alpha1.ReasonUntoleratedTaint, matched: true,
		},
		{
			name:    "affinity",
			message: "2 node(s) didn't match Pod's node affinity/selector",
			reason:  v1alpha1.ReasonNodeAffinityMismatch, matched: true,
		},
		{
			name:    "topology",
			message: "2 node(s) didn't match pod topology spread constraints",
			reason:  v1alpha1.ReasonTopologySpreadUnsatisfied, matched: true,
		},
		{
			name:    "volume",
			message: "pod has unbound immediate PersistentVolumeClaims",
			reason:  v1alpha1.ReasonVolumeBindingFailed, matched: true,
		},
		{
			name:    "near miss",
			message: "scheduler plugin returned an unfamiliar reason",
			reason:  v1alpha1.ReasonUnknown, matched: false,
		},
		{
			name:    "affinity words without known scheduler fragment",
			message: "custom node affinity plugin returned an internal error",
			reason:  v1alpha1.ReasonUnknown, matched: false,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := Parse(test.message, "v1.36.1")
			if got.Matched != test.matched || got.Reason != test.reason {
				t.Fatalf("Parse() = %#v", got)
			}
			if test.resource != "" {
				if len(got.Attributes) != 1 || got.Attributes[0].Value != test.resource {
					t.Fatalf("attributes = %#v", got.Attributes)
				}
			}
		})
	}
}

func FuzzParse(f *testing.F) {
	f.Add("0/1 nodes are available: 1 Insufficient cpu.", "v1.36.1")
	f.Add("ȺInsufficient cpu.", "v1.36.1")
	f.Add("pod has unbound immediate PersistentVolumeClaims", "")
	f.Add("", "")
	f.Fuzz(func(t *testing.T, message, version string) {
		result := Parse(message, version)
		if result.Matched && result.Reason == v1alpha1.ReasonUnknown {
			t.Fatal("matched parser returned Unknown")
		}
	})
}
