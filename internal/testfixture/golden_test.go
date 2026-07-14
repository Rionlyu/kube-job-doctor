package testfixture

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/diagnose"
	"github.com/Rionlyu/kube-job-doctor/internal/evidence"
	"github.com/Rionlyu/kube-job-doctor/internal/report"
	snapshotio "github.com/Rionlyu/kube-job-doctor/internal/snapshot"
)

type goldenExpectation struct {
	outcome    v1alpha1.Outcome
	stage      v1alpha1.LifecycleStage
	reason     v1alpha1.ReasonCode
	confidence v1alpha1.Confidence
}

var goldenExpectations = map[string]goldenExpectation{
	"admission-check-rejected": {
		outcome: v1alpha1.OutcomeBlocked, stage: v1alpha1.StageAdmissionChecks,
		reason: v1alpha1.ReasonAdmissionCheckRejected, confidence: v1alpha1.ConfidenceStructured,
	},
	"completed-job": {
		outcome: v1alpha1.OutcomeSucceeded, stage: v1alpha1.StageTerminal,
		reason: v1alpha1.ReasonSucceeded, confidence: v1alpha1.ConfidenceStructured,
	},
	"image-pull-failure": {
		outcome: v1alpha1.OutcomeBlocked, stage: v1alpha1.StageContainerStartup,
		reason: v1alpha1.ReasonImagePullFailed, confidence: v1alpha1.ConfidenceObserved,
	},
	"localqueue-missing": {
		outcome: v1alpha1.OutcomeBlocked, stage: v1alpha1.StageQueueResolution,
		reason: v1alpha1.ReasonLocalQueueNotFound, confidence: v1alpha1.ConfidenceObserved,
	},
	"pod-unschedulable": {
		outcome: v1alpha1.OutcomeBlocked, stage: v1alpha1.StagePodScheduling,
		reason: v1alpha1.ReasonInsufficientResources, confidence: v1alpha1.ConfidenceMessageDerived,
	},
	"waiting-for-quota": {
		outcome: v1alpha1.OutcomeWaiting, stage: v1alpha1.StageQuotaReservation,
		reason: v1alpha1.ReasonWaitingForQuota, confidence: v1alpha1.ConfidenceStructured,
	},
}

func TestCheckedInScenarios(t *testing.T) {
	t.Parallel()

	root := filepath.Join("..", "..", "testdata", "scenarios")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read scenarios: %v", err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	wantNames := make([]string, 0, len(goldenExpectations))
	for name := range goldenExpectations {
		wantNames = append(wantNames, name)
	}
	sort.Strings(wantNames)
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("scenario directories = %v, want %v", names, wantNames)
	}

	for _, name := range names {
		name := name
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			testGoldenScenario(t, filepath.Join(root, name), goldenExpectations[name])
		})
	}
}

func testGoldenScenario(t *testing.T, directory string, want goldenExpectation) {
	t.Helper()

	assertExactFiles(t, directory, []string{"README.md", "diagnosis.json", "diagnosis.txt", "snapshot.json"})
	snapshotJSON := readFile(t, filepath.Join(directory, "snapshot.json"))
	assertSnapshotPrivacy(t, snapshotJSON)

	snap, err := snapshotio.Decode(bytes.NewReader(snapshotJSON))
	if err != nil {
		t.Fatalf("decode snapshot: %v", err)
	}
	canonicalSnapshot, err := snapshotio.Marshal(snap)
	if err != nil {
		t.Fatalf("marshal snapshot: %v", err)
	}
	if !bytes.Equal(canonicalSnapshot, snapshotJSON) {
		t.Fatal("checked-in snapshot is not canonical")
	}

	diagnosis, err := diagnose.Diagnose(context.Background(), snap, diagnose.Options{
		Source: v1alpha1.DiagnosisSourceSnapshot, ToolVersion: GoldenToolVersion,
	})
	if err != nil {
		t.Fatalf("diagnose snapshot: %v", err)
	}
	primary := findPrimary(t, diagnosis)
	if diagnosis.Outcome != want.outcome || diagnosis.CurrentStage != want.stage ||
		primary.Reason != want.reason || primary.Confidence != want.confidence {
		t.Fatalf(
			"primary tuple = (%s, %s, %s, %s), want (%s, %s, %s, %s)",
			diagnosis.Outcome, diagnosis.CurrentStage, primary.Reason, primary.Confidence,
			want.outcome, want.stage, want.reason, want.confidence,
		)
	}
	if diagnosis.Source != v1alpha1.DiagnosisSourceSnapshot {
		t.Fatalf("source = %q, want snapshot", diagnosis.Source)
	}
	if diagnosis.GeneratedAt != snap.CollectionTime {
		t.Fatalf("generatedAt = %q, want collectionTime %q", diagnosis.GeneratedAt, snap.CollectionTime)
	}
	if diagnosis.SnapshotDigest != snap.Digest {
		t.Fatalf("snapshotDigest = %q, want %q", diagnosis.SnapshotDigest, snap.Digest)
	}
	if err := evidence.ValidateLinks(diagnosis); err != nil {
		t.Fatalf("validate generated evidence links: %v", err)
	}

	assertGoldenRender(t, diagnosis, filepath.Join(directory, "diagnosis.json"), report.RenderJSON)
	assertGoldenRender(t, diagnosis, filepath.Join(directory, "diagnosis.txt"), report.RenderText)

	checkedDiagnosis := decodeDiagnosisStrict(t, readFile(t, filepath.Join(directory, "diagnosis.json")))
	if err := evidence.ValidateLinks(checkedDiagnosis); err != nil {
		t.Fatalf("validate checked-in evidence links: %v", err)
	}
	reencoded, err := report.RenderJSON(checkedDiagnosis)
	if err != nil {
		t.Fatalf("re-render checked-in diagnosis: %v", err)
	}
	if !bytes.Equal(reencoded, readFile(t, filepath.Join(directory, "diagnosis.json"))) {
		t.Fatal("checked-in diagnosis JSON is not canonical")
	}

	readme := string(readFile(t, filepath.Join(directory, "README.md")))
	for _, required := range []string{
		"Provenance: `synthetic`",
		"job-doctor explain --snapshot testdata/scenarios/",
		"not a production incident",
		"contains no customer or production-cluster data",
	} {
		if !strings.Contains(readme, required) {
			t.Errorf("README is missing %q", required)
		}
	}
}

func assertGoldenRender(
	t *testing.T,
	diagnosis v1alpha1.Diagnosis,
	path string,
	render func(v1alpha1.Diagnosis) ([]byte, error),
) {
	t.Helper()
	first, err := render(diagnosis)
	if err != nil {
		t.Fatalf("render %s: %v", filepath.Base(path), err)
	}
	second, err := render(diagnosis)
	if err != nil {
		t.Fatalf("render %s again: %v", filepath.Base(path), err)
	}
	if !bytes.Equal(first, second) {
		t.Fatalf("%s rendering is nondeterministic", filepath.Base(path))
	}
	if !bytes.Equal(first, readFile(t, path)) {
		t.Fatalf("%s differs from checked-in golden", filepath.Base(path))
	}
}

func decodeDiagnosisStrict(t *testing.T, data []byte) v1alpha1.Diagnosis {
	t.Helper()
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	var diagnosis v1alpha1.Diagnosis
	if err := decoder.Decode(&diagnosis); err != nil {
		t.Fatalf("strictly decode diagnosis: %v", err)
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		t.Fatalf("diagnosis has trailing JSON: %v", err)
	}
	return diagnosis
}

func findPrimary(t *testing.T, diagnosis v1alpha1.Diagnosis) v1alpha1.Finding {
	t.Helper()
	for _, finding := range diagnosis.Findings {
		if finding.ID == diagnosis.PrimaryFindingID {
			return finding
		}
	}
	t.Fatalf("primary finding %q is missing", diagnosis.PrimaryFindingID)
	return v1alpha1.Finding{}
}

func assertExactFiles(t *testing.T, directory string, want []string) {
	t.Helper()
	entries, err := os.ReadDir(directory)
	if err != nil {
		t.Fatalf("read scenario directory: %v", err)
	}
	got := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			t.Fatalf("unexpected nested directory %s", entry.Name())
		}
		got = append(got, entry.Name())
	}
	sort.Strings(got)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("files = %v, want %v", got, want)
	}
}

func assertSnapshotPrivacy(t *testing.T, data []byte) {
	t.Helper()
	for _, forbidden := range []string{
		`"args":`, `"command":`, `"env":`, `"kubeconfig":`, `"apiServer":`,
		`"raw":`, `"secret":`, `"password":`, `"token":`, `registry.example`,
	} {
		if bytes.Contains(data, []byte(forbidden)) {
			t.Errorf("snapshot contains forbidden marker %q", forbidden)
		}
	}
}

func readFile(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return data
}
