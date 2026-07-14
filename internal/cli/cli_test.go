package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/collect"
	"github.com/Rionlyu/kube-job-doctor/internal/kubeconfig"
	"github.com/Rionlyu/kube-job-doctor/internal/lineage"
	"github.com/Rionlyu/kube-job-doctor/internal/safecommand"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
	versionpkg "github.com/Rionlyu/kube-job-doctor/internal/version"
)

func TestOfflineExplainDoesNotInitializeLiveAccess(t *testing.T) {
	sealed := validSnapshot(t)
	path := writeSnapshotFixture(t, sealed)
	deps := dependencies{newLive: panicLiveFactory(t)}

	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"explain", "--snapshot", path, "--output", "json",
	}, deps)
	if code != exitSuccess {
		t.Fatalf("exit = %d, want 0; stderr=%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty", stderr)
	}
	var diagnosis v1alpha1.Diagnosis
	decoder := json.NewDecoder(strings.NewReader(stdout))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&diagnosis); err != nil {
		t.Fatalf("decode diagnosis: %v\n%s", err, stdout)
	}
	if diagnosis.Source != v1alpha1.DiagnosisSourceSnapshot {
		t.Fatalf("source = %q, want snapshot", diagnosis.Source)
	}
	if diagnosis.ToolVersion != versionpkg.Version {
		t.Fatalf("toolVersion = %q, want current %q", diagnosis.ToolVersion, versionpkg.Version)
	}
	if diagnosis.GeneratedAt != sealed.CollectionTime {
		t.Fatalf("generatedAt = %q, want collection time %q", diagnosis.GeneratedAt, sealed.CollectionTime)
	}
	if diagnosis.SnapshotDigest != sealed.Digest {
		t.Fatalf("snapshotDigest = %q, want %q", diagnosis.SnapshotDigest, sealed.Digest)
	}
}

func TestNonLiveCommandsNeverInitializeLiveAccess(t *testing.T) {
	deps := dependencies{newLive: panicLiveFactory(t)}
	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{name: "root help", args: []string{"--help"}, want: "Available Commands:"},
		{name: "help command", args: []string{"help", "explain"}, want: "Produce an evidence-backed"},
		{name: "version", args: []string{"version"}, want: "job-doctor "},
		{name: "completion", args: []string{"completion", "bash"}, want: "__start_job-doctor"},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, context.Background(), test.args, deps)
			if code != exitSuccess {
				t.Fatalf("exit = %d, want 0; stderr=%s", code, stderr)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty", stderr)
			}
			if !strings.Contains(stdout, test.want) {
				t.Fatalf("stdout missing %q\n%s", test.want, stdout)
			}
		})
	}
}

func TestOfflineFailuresDoNotInitializeLiveAccess(t *testing.T) {
	sealed := validSnapshot(t)
	validPath := writeSnapshotFixture(t, sealed)
	corruptPath := filepath.Join(t.TempDir(), "corrupt.json")
	if err := os.WriteFile(corruptPath, []byte(`{"apiVersion":"jobdoctor.dev/v1alpha1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	deps := dependencies{newLive: panicLiveFactory(t)}

	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"explain", "--snapshot", corruptPath,
	}, deps)
	if code != exitOperational || stdout != "" || !strings.Contains(stderr, "load offline snapshot") {
		t.Fatalf("corrupt snapshot: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	for _, flag := range [][]string{
		{"--namespace", "other"},
		{"--context", "other"},
		{"--kubeconfig", "other"},
		{"--request-timeout", "5s"},
		{"--snapshot-out", "copy.json"},
		{"--redact-event-messages=false"},
	} {
		args := append([]string{"explain", "--snapshot", validPath}, flag...)
		code, stdout, stderr := runForTest(t, context.Background(), args, deps)
		if code != exitUsage || stdout != "" {
			t.Errorf("offline flag %v: exit=%d stdout=%q stderr=%q", flag, code, stdout, stderr)
		}
	}
}

func TestUsageErrorsOccurBeforeLiveInitialization(t *testing.T) {
	path := writeSnapshotFixture(t, validSnapshot(t))
	deps := dependencies{newLive: panicLiveFactory(t)}
	for _, test := range []struct {
		name string
		args []string
	}{
		{name: "explain missing input", args: []string{"explain"}},
		{name: "explain both inputs", args: []string{"explain", "job/train-42", "--snapshot", path}},
		{name: "explain invalid output", args: []string{"explain", "job/train-42", "--output", "yaml"}},
		{name: "explain invalid subject", args: []string{"explain", "pod/train-42"}},
		{name: "explain stdout snapshot out", args: []string{"explain", "job/train-42", "--snapshot-out", "-"}},
		{name: "explain empty snapshot out", args: []string{"explain", "job/train-42", "--snapshot-out="}},
		{name: "snapshot missing subject", args: []string{"snapshot", "-o", "-"}},
		{name: "snapshot missing output", args: []string{"snapshot", "job/train-42"}},
		{name: "snapshot force stdout", args: []string{"snapshot", "job/train-42", "-o", "-", "--force"}},
		{name: "snapshot invalid subject", args: []string{"snapshot", "pod/train-42", "-o", "-"}},
		{name: "invalid timeout", args: []string{"explain", "job/train-42", "--request-timeout", "later"}},
		{name: "negative timeout", args: []string{"explain", "job/train-42", "--request-timeout", "-1s"}},
		{name: "invalid completion", args: []string{"completion", "tcsh"}},
		{name: "version argument", args: []string{"version", "extra"}},
		{name: "unknown flag", args: []string{"explain", "job/train-42", "--mutation"}},
	} {
		t.Run(test.name, func(t *testing.T) {
			code, stdout, stderr := runForTest(t, context.Background(), test.args, deps)
			if code != exitUsage {
				t.Fatalf("exit = %d, want 2; stderr=%q", code, stderr)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty", stdout)
			}
			if !strings.HasPrefix(stderr, "job-doctor: ") {
				t.Fatalf("stderr = %q, want one Job Doctor error", stderr)
			}
		})
	}
}

func TestLiveExplainCollectsOnceAndReusesSnapshot(t *testing.T) {
	sealed := validSnapshot(t)
	collector := &fakeCollector{snapshot: sealed}
	deps := dependencies{newLive: fakeLiveFactory(collector)}
	path := filepath.Join(t.TempDir(), "incident.json")

	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"explain", "jobs.batch/train-42", "-n", "ignored-by-fake", "--output", "json",
		"--snapshot-out", path, "--redact-event-messages",
	}, deps)
	if code != exitSuccess {
		t.Fatalf("exit = %d, want 0; stderr=%s", code, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q", stderr)
	}
	if collector.calls != 1 {
		t.Fatalf("Collect calls = %d, want 1", collector.calls)
	}
	if collector.subject.Kind != "Job" || collector.subject.Name != "train-42" {
		t.Fatalf("normalized subject = %#v", collector.subject)
	}
	if collector.options.Namespace != "research" || collector.options.ContextMarker != "context:sha256:test" {
		t.Fatalf("collect options = %#v", collector.options)
	}
	if !collector.options.RedactEventMessages {
		t.Fatal("redaction flag was not passed to collector")
	}
	written, err := snapshotio.ReadFile(context.Background(), path)
	if err != nil {
		t.Fatalf("read --snapshot-out: %v", err)
	}
	if !reflect.DeepEqual(written, sealed) {
		t.Fatal("--snapshot-out differs from collected snapshot")
	}
	var diagnosis v1alpha1.Diagnosis
	if err := json.Unmarshal([]byte(stdout), &diagnosis); err != nil {
		t.Fatalf("decode live diagnosis: %v", err)
	}
	if diagnosis.Source != v1alpha1.DiagnosisSourceLive || diagnosis.SnapshotDigest != sealed.Digest {
		t.Fatalf("live diagnosis source/digest = %q/%q", diagnosis.Source, diagnosis.SnapshotDigest)
	}
	if diagnosis.Outcome == "" {
		t.Fatal("live diagnosis did not produce an outcome")
	}
}

func TestLiveOperationalFailureAndExistingSnapshotOutExitOne(t *testing.T) {
	collectionErr := errors.New("forbidden")
	failing := &fakeCollector{err: collectionErr}
	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"explain", "job/train-42",
	}, dependencies{newLive: fakeLiveFactory(failing)})
	if code != exitOperational || stdout != "" || !strings.Contains(stderr, "collect live evidence") {
		t.Fatalf("collection failure: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}

	path := filepath.Join(t.TempDir(), "incident.json")
	if err := os.WriteFile(path, []byte("do not replace"), 0o600); err != nil {
		t.Fatal(err)
	}
	collector := &fakeCollector{snapshot: validSnapshot(t)}
	code, stdout, stderr = runForTest(t, context.Background(), []string{
		"explain", "job/train-42", "--snapshot-out", path,
	}, dependencies{newLive: fakeLiveFactory(collector)})
	if code != exitOperational || stdout != "" || !strings.Contains(stderr, "already exists") {
		t.Fatalf("existing snapshot-out: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "do not replace" {
		t.Fatalf("existing file was replaced: %q", data)
	}
}

func TestForbiddenCollectionErrorIncludesSafeRBACCheck(t *testing.T) {
	command := safecommand.AuthCanIGet("jobs.batch", "research")
	collectionErr := &collect.Error{
		Kind:             collect.ErrorForbidden,
		Operation:        "get",
		Resource:         "Job research/train-42",
		SuggestedCommand: command,
		Err:              errors.New("forbidden"),
	}
	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"explain", "job/train-42",
	}, dependencies{newLive: fakeLiveFactory(&fakeCollector{err: collectionErr})})
	if code != exitOperational || stdout != "" {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	if !strings.Contains(stderr, command) || strings.Contains(command, "delete") {
		t.Fatalf("stderr lacks safe RBAC check %q: %q", command, stderr)
	}
}

func TestSnapshotStdoutAndAtomicFileBehavior(t *testing.T) {
	sealed := validSnapshot(t)
	want, err := snapshotio.Marshal(sealed)
	if err != nil {
		t.Fatal(err)
	}
	collector := &fakeCollector{snapshot: sealed}
	deps := dependencies{newLive: fakeLiveFactory(collector)}

	code, stdout, stderr := runForTest(t, context.Background(), []string{
		"snapshot", "workloads/train-42", "-o", "-", "--request-timeout", "0",
	}, deps)
	if code != exitSuccess || stderr != "" {
		t.Fatalf("stdout snapshot: exit=%d stderr=%q", code, stderr)
	}
	if !bytes.Equal([]byte(stdout), want) {
		t.Fatalf("stdout snapshot differs\n got=%s\nwant=%s", stdout, want)
	}

	path := filepath.Join(t.TempDir(), "incident.json")
	code, stdout, stderr = runForTest(t, context.Background(), []string{
		"snapshot", "job/train-42", "-o", path,
	}, deps)
	if code != exitSuccess || stdout != "" || stderr != "" {
		t.Fatalf("file snapshot: exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("snapshot mode = %o, want 600", info.Mode().Perm())
	}

	code, _, _ = runForTest(t, context.Background(), []string{
		"snapshot", "job/train-42", "-o", path,
	}, deps)
	if code != exitOperational {
		t.Fatalf("overwrite exit = %d, want 1", code)
	}
	code, _, stderr = runForTest(t, context.Background(), []string{
		"snapshot", "job/train-42", "-o", path, "--force",
	}, deps)
	if code != exitSuccess {
		t.Fatalf("forced overwrite exit = %d, want 0; stderr=%s", code, stderr)
	}
}

func TestVersionTextAndJSON(t *testing.T) {
	deps := dependencies{newLive: panicLiveFactory(t)}
	code, stdout, stderr := runForTest(t, context.Background(), []string{"version"}, deps)
	if code != exitSuccess || stderr != "" {
		t.Fatalf("text version: exit=%d stderr=%q", code, stderr)
	}
	wantText := versionpkg.Current().String() + "\n"
	if stdout != wantText {
		t.Fatalf("version text = %q, want %q", stdout, wantText)
	}

	code, stdout, stderr = runForTest(t, context.Background(), []string{"version", "-o", "json"}, deps)
	if code != exitSuccess || stderr != "" || !strings.HasSuffix(stdout, "\n") {
		t.Fatalf("JSON version: exit=%d stderr=%q stdout=%q", code, stderr, stdout)
	}
	var info versionpkg.Info
	if err := json.Unmarshal([]byte(stdout), &info); err != nil {
		t.Fatalf("decode version JSON: %v", err)
	}
	if info != versionpkg.Current() {
		t.Fatalf("version JSON = %#v, want %#v", info, versionpkg.Current())
	}
}

func TestOutputWriterFailuresAreOperational(t *testing.T) {
	writeErr := errors.New("broken pipe")
	sealed := validSnapshot(t)
	for _, test := range []struct {
		name string
		args []string
		deps dependencies
	}{
		{name: "version", args: []string{"version"}, deps: dependencies{newLive: panicLiveFactory(t)}},
		{name: "explain", args: []string{"explain", "job/train-42"}, deps: dependencies{newLive: fakeLiveFactory(&fakeCollector{snapshot: sealed})}},
		{name: "snapshot", args: []string{"snapshot", "job/train-42", "-o", "-"}, deps: dependencies{newLive: fakeLiveFactory(&fakeCollector{snapshot: sealed})}},
		{name: "completion", args: []string{"completion", "bash"}, deps: dependencies{newLive: panicLiveFactory(t)}},
		{name: "root help", args: []string{"--help"}, deps: dependencies{newLive: panicLiveFactory(t)}},
		{name: "implicit help", args: []string{}, deps: dependencies{newLive: panicLiveFactory(t)}},
		{name: "help command", args: []string{"help", "explain"}, deps: dependencies{newLive: panicLiveFactory(t)}},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stderr bytes.Buffer
			code := run(context.Background(), test.args, Streams{
				Out:    failingWriter{err: writeErr},
				ErrOut: &stderr,
			}, test.deps)
			if code != exitOperational {
				t.Fatalf("exit = %d, want 1; stderr=%q", code, stderr.String())
			}
			if !strings.Contains(stderr.String(), writeErr.Error()) {
				t.Fatalf("stderr = %q, want writer error", stderr.String())
			}
		})
	}
}

func TestCanceledContextIsOperational(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	collector := &fakeCollector{err: context.Canceled}
	code, stdout, stderr := runForTest(t, ctx, []string{
		"explain", "job/train-42",
	}, dependencies{newLive: fakeLiveFactory(collector)})
	if code != exitOperational || stdout != "" || !strings.Contains(stderr, "context canceled") {
		t.Fatalf("exit=%d stdout=%q stderr=%q", code, stdout, stderr)
	}
}

type fakeCollector struct {
	snapshot v1alpha1.WorkloadSnapshot
	err      error
	calls    int
	subject  lineage.Subject
	options  collect.Options
}

func (collector *fakeCollector) Collect(
	_ context.Context,
	subject lineage.Subject,
	options collect.Options,
) (v1alpha1.WorkloadSnapshot, error) {
	collector.calls++
	collector.subject = subject
	collector.options = options
	return collector.snapshot, collector.err
}

func fakeLiveFactory(collector snapshotCollector) liveFactory {
	return func(*kubeconfig.Flags) (liveSession, error) {
		return liveSession{
			collector:     collector,
			namespace:     "research",
			contextMarker: "context:sha256:test",
		}, nil
	}
}

func panicLiveFactory(t *testing.T) liveFactory {
	t.Helper()
	return func(*kubeconfig.Flags) (liveSession, error) {
		t.Fatal("live factory was initialized")
		return liveSession{}, nil
	}
}

func runForTest(
	t *testing.T,
	ctx context.Context,
	args []string,
	deps dependencies,
) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	code := run(ctx, args, Streams{Out: &stdout, ErrOut: &stderr}, deps)
	return code, stdout.String(), stderr.String()
}

func writeSnapshotFixture(t *testing.T, snapshot v1alpha1.WorkloadSnapshot) string {
	t.Helper()
	data, err := snapshotio.Marshal(snapshot)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "incident.json")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func validSnapshot(t *testing.T) v1alpha1.WorkloadSnapshot {
	t.Helper()
	input := v1alpha1.WorkloadSnapshot{
		APIVersion:      v1alpha1.APIVersion,
		Kind:            v1alpha1.SnapshotKind,
		SchemaVersion:   v1alpha1.SchemaVersion,
		ToolVersion:     "v0.1.0-fixture",
		CollectionTime:  "2026-07-13T10:00:00Z",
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
			CreationTime: "2026-07-13T09:59:00Z",
			Generation:   1,
		},
		ResourceFlavors: []v1alpha1.ResourceFlavor{},
		AdmissionChecks: []v1alpha1.AdmissionCheck{},
		Pods:            []v1alpha1.Pod{},
		Events:          []v1alpha1.Event{},
	}
	sealed, err := snapshotio.Seal(input)
	if err != nil {
		t.Fatalf("seal CLI fixture: %v", err)
	}
	return sealed
}

type failingWriter struct {
	err error
}

func (writer failingWriter) Write([]byte) (int, error) {
	return 0, writer.err
}
