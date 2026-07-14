package messageparse

import (
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestParseKueueQuota(t *testing.T) {
	tests := []struct {
		name         string
		message      string
		wantMatched  bool
		wantReason   v1alpha1.ReasonCode
		wantResource string
	}{
		{
			name: "unused quota",
			message: "couldn't assign flavors to pod set one: insufficient unused quota for " +
				"example.com/gpu in flavor default, 1 more needed",
			wantMatched: true, wantReason: v1alpha1.ReasonWaitingForQuota, wantResource: "example.com/gpu",
		},
		{
			name:         "unicode case fold before quota fragment",
			message:      "ȺInsufficient unused quota for cpu in flavor default, 1 more needed",
			wantMatched:  true,
			wantReason:   v1alpha1.ReasonWaitingForQuota,
			wantResource: "cpu",
		},
		{
			name: "maximum capacity",
			message: "couldn't assign flavors to pod set one: insufficient quota for cpu in flavor default, " +
				"previously considered podsets requests (0) + current podset request (3) > maximum capacity (2)",
			wantMatched: true, wantReason: v1alpha1.ReasonExceedsMaxQuota, wantResource: "cpu",
		},
		{
			name: "preemption takes precedence over quota fragment",
			message: "couldn't assign flavors to pod set one: insufficient unused quota for cpu in flavor default, " +
				"1 more needed. Pending the preemption of 1 workload(s)",
			wantMatched: true, wantReason: v1alpha1.ReasonWaitingForPreemptedWorkloads,
		},
		{
			name:        "topology",
			message:     `couldn't assign flavors to pod set one: topology "tas-single-level" doesn't allow to fit any of 1 pod(s)`,
			wantMatched: true, wantReason: v1alpha1.ReasonTopologyPlacementFailed,
		},
		{
			name:        "requested topology level missing from flavor",
			message:     `couldn't assign flavors to pod set one: Flavor "tas-default" does not contain the requested level`,
			wantMatched: true, wantReason: v1alpha1.ReasonTopologyPlacementFailed,
		},
		{
			name:        "missing flavor",
			message:     "couldn't assign flavors to pod set one: flavor deleted-flavor not found",
			wantMatched: true, wantReason: v1alpha1.ReasonNoMatchingFlavor,
		},
		{
			name:        "flavor node affinity mismatch",
			message:     "couldn't assign flavors to pod set one: flavor one doesn't match node affinity",
			wantMatched: true, wantReason: v1alpha1.ReasonNoMatchingFlavor,
		},
		{
			name:        "resource unavailable in cluster queue",
			message:     "couldn't assign flavors to pod set one: resource example.com/gpu unavailable in ClusterQueue",
			wantMatched: true, wantReason: v1alpha1.ReasonNoMatchingFlavor,
		},
		{
			name:        "unrecognized pending detail",
			message:     "Workload namespace doesn't match ClusterQueue selector",
			wantMatched: false, wantReason: v1alpha1.ReasonUnknown,
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := ParseKueueQuota(test.message)
			if got.Matched != test.wantMatched || got.Reason != test.wantReason {
				t.Fatalf("ParseKueueQuota() = %#v", got)
			}
			resource := ""
			for _, attribute := range got.Attributes {
				if attribute.Name == "resource" {
					resource = attribute.Value
				}
			}
			if resource != test.wantResource {
				t.Fatalf("resource = %q, want %q", resource, test.wantResource)
			}
		})
	}
}

func FuzzParseKueueQuota(f *testing.F) {
	f.Add("insufficient unused quota for cpu in flavor default, 1 more needed")
	f.Add("ȺInsufficient unused quota for cpu in flavor default, 1 more needed")
	f.Add(`topology "zone" doesn't allow to fit any of 1 pod(s)`)
	f.Add("")
	f.Fuzz(func(t *testing.T, message string) {
		first := ParseKueueQuota(message)
		second := ParseKueueQuota(message)
		if first.Matched != second.Matched || first.Reason != second.Reason {
			t.Fatalf("non-deterministic result: %#v != %#v", first, second)
		}
	})
}
