package messageparse

import (
	"reflect"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func FuzzSchedulerMessage(f *testing.F) {
	for _, seed := range []struct {
		message string
		version string
	}{
		{"0/4 nodes are available: 4 Insufficient nvidia.com/gpu.", "v1.36.1"},
		{"ȺInsufficient cpu.", "v1.36.1"},
		{"0/2 nodes are available: 2 node(s) had untolerated taint {dedicated: gpu}.", "v1.36.1"},
		{"pod has unbound immediate PersistentVolumeClaims", "v1.34.0"},
		{"", ""},
		{string([]byte{0xff, 0x00, 'x'}), "future"},
	} {
		f.Add(seed.message, seed.version)
	}

	f.Fuzz(func(t *testing.T, message, version string) {
		first := Parse(message, version)
		second := Parse(message, version)
		if !reflect.DeepEqual(first, second) {
			t.Fatalf("parser is nondeterministic: %#v != %#v", first, second)
		}
		if !knownSchedulerReason(first.Reason) {
			t.Fatalf("parser returned unsupported reason %q", first.Reason)
		}
		if first.Matched && first.Reason == v1alpha1.ReasonUnknown {
			t.Fatal("matched parser result returned Unknown")
		}
		if first.Attributes == nil {
			t.Fatal("parser returned a nil attributes slice")
		}
	})
}

func knownSchedulerReason(reason v1alpha1.ReasonCode) bool {
	switch reason {
	case v1alpha1.ReasonInsufficientResources,
		v1alpha1.ReasonUntoleratedTaint,
		v1alpha1.ReasonNodeAffinityMismatch,
		v1alpha1.ReasonTopologySpreadUnsatisfied,
		v1alpha1.ReasonVolumeBindingFailed,
		v1alpha1.ReasonUnknown:
		return true
	default:
		return false
	}
}

func BenchmarkSchedulerMessage(b *testing.B) {
	const message = "0/100 nodes are available: 40 Insufficient cpu, 30 node(s) had untolerated taint {dedicated: gpu}, 30 node(s) didn't match Pod's node affinity/selector."
	for b.Loop() {
		_ = Parse(message, "v1.36.1")
	}
}
