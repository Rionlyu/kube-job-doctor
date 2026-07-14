package snapshot

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestSealVerifyAndDecode(t *testing.T) {
	input := testSnapshot()
	before := cloneForTest(t, input)

	sealed, err := Seal(input)
	if err != nil {
		t.Fatalf("Seal() error = %v", err)
	}
	if sealed.Digest == "" {
		t.Fatal("Seal() returned empty digest")
	}
	if !reflect.DeepEqual(input, before) {
		t.Fatal("Seal() mutated input")
	}
	if err := Verify(sealed); err != nil {
		t.Fatalf("Verify() error = %v", err)
	}

	data, err := Marshal(sealed)
	if err != nil {
		t.Fatalf("Marshal() error = %v", err)
	}
	if !bytes.HasSuffix(data, []byte{'\n'}) {
		t.Fatal("Marshal() did not append newline")
	}
	decoded, err := Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("Decode() error = %v", err)
	}
	if !reflect.DeepEqual(decoded, sealed) {
		t.Fatalf("decoded snapshot differs:\n got %#v\nwant %#v", decoded, sealed)
	}
}

func TestCanonicalDigestOmitsDigestProperty(t *testing.T) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	canonical, err := canonicalBytesWithoutDigest(sealed)
	if err != nil {
		t.Fatal(err)
	}

	var fields map[string]json.RawMessage
	if err := json.Unmarshal(canonical, &fields); err != nil {
		t.Fatalf("decode canonical JSON: %v", err)
	}
	if _, present := fields["digest"]; present {
		t.Fatalf("canonical JSON contains digest property: %s", canonical)
	}
	sum := sha256.Sum256(canonical)
	if got, want := fmt.Sprintf("%x", sum), sealed.Digest; got != want {
		t.Fatalf("digest = %q, want SHA-256 of digestless canonical JSON %q", want, got)
	}
}

func TestSealCanonicalizesOrdering(t *testing.T) {
	first := testSnapshot()
	first.Events = []v1alpha1.Event{
		testEvent("second", "2026-07-13T10:01:00+02:00"),
		testEvent("first", "2026-07-13T08:00:00Z"),
	}
	first.Resolution.EventsState = v1alpha1.ResolutionFound
	second := cloneForTest(t, first)
	second.Events[0], second.Events[1] = second.Events[1], second.Events[0]

	sealedFirst, err := Seal(first)
	if err != nil {
		t.Fatalf("Seal(first): %v", err)
	}
	sealedSecond, err := Seal(second)
	if err != nil {
		t.Fatalf("Seal(second): %v", err)
	}
	if sealedFirst.Digest != sealedSecond.Digest {
		t.Fatalf("digests differ: %s != %s", sealedFirst.Digest, sealedSecond.Digest)
	}
	firstJSON, _ := Marshal(sealedFirst)
	secondJSON, _ := Marshal(sealedSecond)
	if !bytes.Equal(firstJSON, secondJSON) {
		t.Fatal("canonical JSON differs for equivalent ordering")
	}
}

func TestDecodeRejectsUnknownTrailingAndTamperedContent(t *testing.T) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name              string
		data              []byte
		want              error
		wantText          string
		legacyDigestValid bool
	}{
		{
			name:     "unknown field",
			data:     bytes.Replace(data, []byte(`"kind":`), []byte(`"unknown": true, "kind":`), 1),
			wantText: `unknown field "unknown"`,
		},
		{
			name:              "case-sensitive top-level key",
			data:              bytes.Replace(data, []byte(`"kind": "WorkloadSnapshot"`), []byte(`"Kind": "WorkloadSnapshot"`), 1),
			wantText:          `unknown field "Kind"`,
			legacyDigestValid: true,
		},
		{
			name:              "case-sensitive nested key",
			data:              bytes.Replace(data, []byte(`"name": "train-42"`), []byte(`"Name": "train-42"`), 1),
			wantText:          `unknown field "subject.Name"`,
			legacyDigestValid: true,
		},
		{
			name: "duplicate top-level key",
			data: bytes.Replace(
				data,
				[]byte(`"kind": "WorkloadSnapshot"`),
				[]byte(`"kind": "shadow", "kind": "WorkloadSnapshot"`),
				1,
			),
			wantText:          `duplicate field "kind"`,
			legacyDigestValid: true,
		},
		{
			name: "duplicate nested key",
			data: bytes.Replace(
				data,
				[]byte(`"name": "train-42"`),
				[]byte(`"name": "shadow", "name": "train-42"`),
				1,
			),
			wantText:          `duplicate field "subject.name"`,
			legacyDigestValid: true,
		},
		{
			name: "escaped duplicate key",
			data: bytes.Replace(
				data,
				[]byte(`"kind": "WorkloadSnapshot"`),
				[]byte(`"\u006bind": "shadow", "kind": "WorkloadSnapshot"`),
				1,
			),
			wantText:          `duplicate field "kind"`,
			legacyDigestValid: true,
		},
		{
			name: "trailing document",
			data: append(append([]byte{}, data...), []byte("{}")...),
		},
		{
			name: "tampered content",
			data: bytes.Replace(data, []byte("v0.1.0-dev"), []byte("v0.1.0-tampered"), 1),
			want: ErrDigestMismatch,
		},
		{
			name: "null required array",
			data: bytes.Replace(data, []byte(`"events": []`), []byte(`"events": null`), 1),
		},
		{
			name: "null optional scalar",
			data: bytes.Replace(data, []byte(`"creationTime": "2026-07-13T07:59:00Z"`), []byte(`"creationTime": null`), 1),
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if test.legacyDigestValid {
				assertLegacyDecoderPreservesValidDigest(t, test.data)
			}
			_, err := Decode(bytes.NewReader(test.data))
			if err == nil {
				t.Fatal("Decode() unexpectedly succeeded")
			}
			if test.want != nil && !errors.Is(err, test.want) {
				t.Fatalf("Decode() error = %v, want errors.Is(%v)", err, test.want)
			}
			if test.wantText != "" && !strings.Contains(err.Error(), test.wantText) {
				t.Fatalf("Decode() error = %v, want text %q", err, test.wantText)
			}
		})
	}
}

func TestMarshalEnforcesEncodedSizeLimit(t *testing.T) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}

	atLimit, err := marshalWithLimit(sealed, len(encoded))
	if err != nil {
		t.Fatalf("marshalWithLimit() at exact limit: %v", err)
	}
	if !bytes.Equal(atLimit, encoded) {
		t.Fatal("marshalWithLimit() changed encoded output")
	}
	if _, err := marshalWithLimit(sealed, len(encoded)-1); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("marshalWithLimit() over limit error = %v, want ErrTooLarge", err)
	}
}

func TestSealRejectsInvalidNestedTimestamps(t *testing.T) {
	tests := []struct {
		name string
		edit func(*v1alpha1.WorkloadSnapshot)
	}{
		{name: "job creation", edit: func(snapshot *v1alpha1.WorkloadSnapshot) { snapshot.Job.CreationTime = "yesterday" }},
		{name: "workload creation", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			addTestWorkload(snapshot)
			snapshot.Workload.CreationTime = "yesterday"
		}},
		{name: "pod creation", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Pods = []v1alpha1.Pod{{CreationTime: "yesterday"}}
		}},
		{name: "admission check transition", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			addTestWorkload(snapshot)
			snapshot.Workload.AdmissionChecks = []v1alpha1.WorkloadAdmissionCheck{{
				Name: "check", State: "Pending", LastTransitionTime: "yesterday", PodSetNames: []string{},
			}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := testSnapshot()
			test.edit(&snapshot)
			if _, err := Seal(snapshot); err == nil {
				t.Fatal("Seal() accepted an invalid timestamp")
			}
		})
	}
}

func TestSealRejectsUnsafeRedactionMarkers(t *testing.T) {
	tests := []struct {
		name string
		edit func(*v1alpha1.WorkloadSnapshot)
	}{
		{name: "source context", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.SourceContext = "production-cluster"
		}},
		{name: "image", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.PodTemplate.Containers = []v1alpha1.ContainerResources{{
				Name: "trainer", ImageDigest: "private.registry/team/image:secret",
			}}
		}},
		{name: "container waiting message", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Pods = []v1alpha1.Pod{{ContainerStatuses: []v1alpha1.ContainerStatus{{
				Name: "trainer", WaitingMessage: "registry credentials rejected",
			}}}}
		}},
		{name: "redacted event", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Events = []v1alpha1.Event{{MessageRedacted: true, Message: "sensitive scheduler text"}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := testSnapshot()
			test.edit(&snapshot)
			if _, err := Seal(snapshot); err == nil {
				t.Fatal("Seal() accepted an unsafe redaction marker")
			}
		})
	}
}

func TestSealRejectsSchemaSemanticViolations(t *testing.T) {
	tests := []struct {
		name     string
		edit     func(*v1alpha1.WorkloadSnapshot)
		wantText string
	}{
		{name: "empty nested reference", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.Reference.Name = ""
		}},
		{name: "empty container name", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.PodTemplate.Containers = []v1alpha1.ContainerResources{{Name: ""}}
		}},
		{name: "negative job status count", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.Status.Failed = -1
		}},
		{name: "empty managedBy", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			empty := ""
			snapshot.Job.ManagedBy = &empty
		}, wantText: "job.managedBy must not be empty"},
		{name: "negative LocalQueue generation", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Resolution.LocalQueueState = v1alpha1.ResolutionFound
			snapshot.LocalQueue = &v1alpha1.LocalQueue{
				Reference: v1alpha1.ObjectReference{
					APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "LocalQueue",
					Namespace: "research", Name: "default",
				},
				Generation:   -1,
				ClusterQueue: "shared",
			}
		}, wantText: "localQueue generation must not be negative"},
		{name: "negative ClusterQueue generation", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Resolution.ClusterQueueState = v1alpha1.ResolutionFound
			snapshot.ClusterQueue = &v1alpha1.ClusterQueue{
				Reference: v1alpha1.ObjectReference{
					APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "ClusterQueue", Name: "shared",
				},
				Generation: -1,
			}
		}, wantText: "clusterQueue generation must not be negative"},
		{name: "negative container restart count", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Pods = []v1alpha1.Pod{{
				Reference:         v1alpha1.ObjectReference{APIVersion: "v1", Kind: "Pod", Namespace: "research", Name: "train-42-pod"},
				ContainerStatuses: []v1alpha1.ContainerStatus{{Name: "trainer", RestartCount: -1}},
			}}
		}},
		{name: "empty condition type", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.Conditions = []v1alpha1.Condition{{Status: "True"}}
		}},
		{name: "invalid topology max skew", edit: func(snapshot *v1alpha1.WorkloadSnapshot) {
			snapshot.Job.PodTemplate.TopologySpread = []v1alpha1.TopologySpreadConstraint{{MaxSkew: 0}}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			snapshot := testSnapshot()
			test.edit(&snapshot)
			_, err := Seal(snapshot)
			if err == nil {
				t.Fatal("Seal() accepted a value rejected by the snapshot schema")
			}
			if test.wantText != "" && !strings.Contains(err.Error(), test.wantText) {
				t.Fatalf("Seal() error = %v, want text %q", err, test.wantText)
			}
		})
	}
}

func addTestWorkload(snapshot *v1alpha1.WorkloadSnapshot) {
	snapshot.Resolution.WorkloadState = v1alpha1.ResolutionFound
	snapshot.Workload = &v1alpha1.Workload{
		Reference: v1alpha1.ObjectReference{
			APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload",
			Namespace: "research", Name: "train-42-workload",
		},
	}
}

func TestDecodeAllowsWhitespaceTrailer(t *testing.T) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	data, err := Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte(" \n\t")...)
	if _, err := Decode(bytes.NewReader(data)); err != nil {
		t.Fatalf("Decode() whitespace trailer error = %v", err)
	}
}

func TestWriteFileAtomic(t *testing.T) {
	sealed, err := Seal(testSnapshot())
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "incident.json")
	if err := WriteFileAtomic(context.Background(), path, sealed, false); err != nil {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := info.Mode().Perm(); got != 0o600 {
		t.Fatalf("mode = %o, want 600", got)
	}
	if err := WriteFileAtomic(context.Background(), path, sealed, false); !errors.Is(err, ErrExists) {
		t.Fatalf("second write error = %v, want ErrExists", err)
	}

	changed := testSnapshot()
	changed.ToolVersion = "v0.1.1"
	resealed, err := Seal(changed)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteFileAtomic(context.Background(), path, resealed, true); err != nil {
		t.Fatalf("forced write error = %v", err)
	}
	read, err := ReadFile(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	if read.ToolVersion != "v0.1.1" {
		t.Fatalf("forced content toolVersion = %q", read.ToolVersion)
	}
}

func TestReadAndWriteHonorCanceledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := ReadFile(ctx, "unused"); !errors.Is(err, context.Canceled) {
		t.Fatalf("ReadFile() error = %v", err)
	}
	if err := WriteFileAtomic(ctx, "unused", testSnapshot(), false); !errors.Is(err, context.Canceled) {
		t.Fatalf("WriteFileAtomic() error = %v", err)
	}
}

func TestRedaction(t *testing.T) {
	message := "private scheduler detail"
	first := RedactEventMessage(message)
	if first != RedactEventMessage(message) {
		t.Fatal("event redaction is not deterministic")
	}
	if strings.Contains(first, message) || !strings.HasPrefix(first, "redacted:sha256:") {
		t.Fatalf("unsafe event marker %q", first)
	}
	image := "private.registry.example/team/model:secret"
	if got := RedactImage(image); got == "" || strings.Contains(got, image) {
		t.Fatalf("unsafe image marker %q", got)
	}
	if got := RedactImage(""); got != "" {
		t.Fatalf("RedactImage(empty) = %q", got)
	}
}

func BenchmarkSealAndMarshal(b *testing.B) {
	input := testSnapshot()
	input.Events = make([]v1alpha1.Event, 2000)
	for index := range input.Events {
		input.Events[index] = testEvent(
			fmt.Sprintf("event-%04d", index),
			"2026-07-13T08:00:00Z",
		)
	}
	input.Resolution.EventsState = v1alpha1.ResolutionFound
	b.ReportAllocs()
	for b.Loop() {
		sealed, err := Seal(input)
		if err != nil {
			b.Fatal(err)
		}
		if _, err := Marshal(sealed); err != nil {
			b.Fatal(err)
		}
	}
}

func testSnapshot() v1alpha1.WorkloadSnapshot {
	return v1alpha1.WorkloadSnapshot{
		APIVersion:      v1alpha1.APIVersion,
		Kind:            v1alpha1.SnapshotKind,
		SchemaVersion:   v1alpha1.SchemaVersion,
		ToolVersion:     "v0.1.0-dev",
		CollectionTime:  "2026-07-13T10:00:00+02:00",
		Subject:         v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid"},
		KueueAPIVersion: "kueue.x-k8s.io/v1beta2",
		DigestAlgorithm: v1alpha1.DigestAlgorithmSHA256,
		Resolution: v1alpha1.CollectionResolution{
			JobOwnerState:        v1alpha1.ResolutionFound,
			WorkloadState:        v1alpha1.ResolutionAbsent,
			WorkloadCandidates:   []v1alpha1.ObjectReference{},
			QueueNameSource:      v1alpha1.QueueNameSourceNone,
			LocalQueueState:      v1alpha1.ResolutionAbsent,
			ClusterQueueState:    v1alpha1.ResolutionNotCollected,
			ResourceFlavorsState: v1alpha1.ResolutionNotCollected,
			AdmissionChecksState: v1alpha1.ResolutionNotCollected,
			PodsState:            v1alpha1.ResolutionAbsent,
			EventsState:          v1alpha1.ResolutionAbsent,
		},
		Job: &v1alpha1.Job{
			Reference:    v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid"},
			CreationTime: "2026-07-13T09:59:00+02:00",
			Generation:   1,
		},
		ResourceFlavors: []v1alpha1.ResourceFlavor{},
		AdmissionChecks: []v1alpha1.AdmissionCheck{},
		Pods:            []v1alpha1.Pod{},
		Events:          []v1alpha1.Event{},
	}
}

func testEvent(name, observed string) v1alpha1.Event {
	return v1alpha1.Event{
		Reference:      v1alpha1.ObjectReference{APIVersion: "v1", Kind: "Event", Namespace: "research", Name: name, UID: name + "-uid"},
		InvolvedObject: v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42", UID: "job-uid"},
		Reason:         "Example",
		Message:        name,
		Count:          1,
		ObservedTime:   observed,
	}
}

func cloneForTest(t *testing.T, in v1alpha1.WorkloadSnapshot) v1alpha1.WorkloadSnapshot {
	t.Helper()
	data, err := json.Marshal(in)
	if err != nil {
		t.Fatalf("clone marshal: %v", err)
	}
	var out v1alpha1.WorkloadSnapshot
	if err := json.Unmarshal(data, &out); err != nil {
		t.Fatalf("clone unmarshal: %v", err)
	}
	return out
}

func assertLegacyDecoderPreservesValidDigest(t *testing.T, data []byte) {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var decoded v1alpha1.WorkloadSnapshot
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatalf("standard encoding/json decoder rejected valid-digest mutation: %v", err)
	}
	if err := Verify(decoded); err != nil {
		t.Fatalf("mutation unexpectedly changed the decoded snapshot digest: %v", err)
	}
}
