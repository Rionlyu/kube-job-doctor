package snapshot

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestDecodeRejectsMissingRequiredJSONMembersWithValidDigest(t *testing.T) {
	snapshot := testSnapshot()
	snapshot.Resolution.LocalQueueState = v1alpha1.ResolutionFound
	snapshot.LocalQueue = &v1alpha1.LocalQueue{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "kueue.x-k8s.io/v1beta2",
			Kind:       "LocalQueue",
			Namespace:  "research",
			Name:       "research-queue",
		},
		Generation:   0,
		ClusterQueue: "shared-cluster-queue",
		Conditions:   []v1alpha1.Condition{},
		Reservations: []v1alpha1.NamedValue{},
	}
	snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionFound
	snapshot.ClusterQueue = &v1alpha1.ClusterQueue{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "kueue.x-k8s.io/v1beta2",
			Kind:       "ClusterQueue",
			Name:       "shared-cluster-queue",
		},
		Generation:      0,
		Conditions:      []v1alpha1.Condition{},
		AdmissionChecks: []string{},
		Quotas:          []v1alpha1.FlavorQuota{},
	}
	snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
	snapshot.Events = []v1alpha1.Event{{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "v1",
			Kind:       "Event",
			Namespace:  "research",
			Name:       "event-1",
		},
		InvolvedObject:  snapshot.Subject,
		MessageRedacted: false,
		Count:           1,
	}}

	sealed, err := Seal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name     string
		path     []any
		wantPath string
	}{
		{
			name:     "LocalQueue generation",
			path:     []any{"localQueue", "generation"},
			wantPath: "$.localQueue.generation",
		},
		{
			name:     "ClusterQueue generation",
			path:     []any{"clusterQueue", "generation"},
			wantPath: "$.clusterQueue.generation",
		},
		{
			name:     "nested required bool",
			path:     []any{"job", "podTemplate", "affinity", "nodeAffinityPresent"},
			wantPath: "$.job.podTemplate.affinity.nodeAffinityPresent",
		},
		{
			name:     "required bool in slice element",
			path:     []any{"events", 0, "messageRedacted"},
			wantPath: "$.events[0].messageRedacted",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			mutated := deleteJSONPropertyForTest(t, data, test.path...)

			var legacyDecoded v1alpha1.WorkloadSnapshot
			if err := json.Unmarshal(mutated, &legacyDecoded); err != nil {
				t.Fatalf("decode valid-digest mutation with encoding/json: %v", err)
			}
			if err := Verify(legacyDecoded); err != nil {
				t.Fatalf("mutation unexpectedly changed the typed snapshot digest: %v", err)
			}

			_, err := Decode(bytes.NewReader(mutated))
			if err == nil {
				t.Fatal("Decode() accepted a missing required JSON property")
			}
			if !strings.Contains(err.Error(), test.wantPath) {
				t.Fatalf("Decode() error = %v, want path %q", err, test.wantPath)
			}
		})
	}
}

func TestValidateRequiredJSONMembersReturnsErrorsInsteadOfPanicking(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		typ  any
	}{
		{name: "nil type", data: []byte(`{}`)},
		{name: "malformed JSON", data: []byte(`{`), typ: v1alpha1.WorkloadSnapshot{}},
		{name: "wrong root shape", data: []byte(`[]`), typ: v1alpha1.WorkloadSnapshot{}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if err := validateRequiredJSONMembers(test.data, reflect.TypeOf(test.typ)); err == nil {
				t.Fatal("validateRequiredJSONMembers() unexpectedly succeeded")
			}
		})
	}
}

func deleteJSONPropertyForTest(t *testing.T, data []byte, path ...any) []byte {
	t.Helper()
	if len(path) == 0 {
		t.Fatal("delete path is empty")
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	var document any
	if err := decoder.Decode(&document); err != nil {
		t.Fatal(err)
	}

	current := document
	for _, segment := range path[:len(path)-1] {
		switch segment := segment.(type) {
		case string:
			object, ok := current.(map[string]any)
			if !ok {
				t.Fatalf("path segment %q does not select an object", segment)
			}
			current, ok = object[segment]
			if !ok {
				t.Fatalf("path segment %q is absent", segment)
			}
		case int:
			array, ok := current.([]any)
			if !ok || segment < 0 || segment >= len(array) {
				t.Fatalf("path index %d does not select an array element", segment)
			}
			current = array[segment]
		default:
			t.Fatalf("unsupported path segment type %T", segment)
		}
	}

	name, ok := path[len(path)-1].(string)
	if !ok {
		t.Fatalf("final path segment has type %T, want string", path[len(path)-1])
	}
	object, ok := current.(map[string]any)
	if !ok {
		t.Fatalf("final path parent for %q is not an object", name)
	}
	if _, present := object[name]; !present {
		t.Fatalf("property %q is already absent", name)
	}
	delete(object, name)

	mutated, err := json.Marshal(document)
	if err != nil {
		t.Fatal(err)
	}
	return mutated
}
