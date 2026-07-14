package report

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestParseFormat(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		input string
		want  Format
	}{
		{input: "text", want: FormatText},
		{input: "json", want: FormatJSON},
	} {
		t.Run(test.input, func(t *testing.T) {
			t.Parallel()
			got, err := ParseFormat(test.input)
			if err != nil {
				t.Fatalf("ParseFormat(%q) error = %v", test.input, err)
			}
			if got != test.want {
				t.Fatalf("ParseFormat(%q) = %q, want %q", test.input, got, test.want)
			}
		})
	}

	if _, err := ParseFormat("yaml"); err == nil {
		t.Fatal("ParseFormat(yaml) succeeded")
	}
}

func TestRenderJSONIsDeterministicAndNormalizesSlicesWithoutMutation(t *testing.T) {
	t.Parallel()

	diagnosis := validDiagnosis()
	diagnosis.RelatedObjects.References = nil
	diagnosis.Stages[0].EvidenceIDs = nil
	diagnosis.Findings[0].SuggestedCommands = nil
	diagnosis.Findings[0].Limitations = nil
	diagnosis.SuggestedCommands = nil
	diagnosis.Limitations = nil
	original := cloneDiagnosis(t, diagnosis)

	first, err := RenderJSON(diagnosis)
	if err != nil {
		t.Fatalf("RenderJSON() error = %v", err)
	}
	second, err := RenderJSON(diagnosis)
	if err != nil {
		t.Fatalf("second RenderJSON() error = %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("RenderJSON() was not byte-for-byte deterministic")
	}
	if !bytes.HasSuffix(first, []byte("\n")) {
		t.Fatal("RenderJSON() did not end with a newline")
	}
	if bytes.Contains(first, []byte(`\u003cquota\u003e`)) || !bytes.Contains(first, []byte(`<quota>`)) {
		t.Fatalf("RenderJSON() unexpectedly HTML-escaped evidence: %s", first)
	}
	for _, expected := range []string{
		`"references": []`,
		`"evidenceIds": []`,
		`"suggestedCommands": []`,
		`"limitations": []`,
	} {
		if !bytes.Contains(first, []byte(expected)) {
			t.Errorf("RenderJSON() missing normalized array %s", expected)
		}
	}
	if !reflect.DeepEqual(diagnosis, original) {
		t.Fatal("RenderJSON() mutated its input")
	}

	decoder := json.NewDecoder(bytes.NewReader(first))
	decoder.DisallowUnknownFields()
	var decoded v1alpha1.Diagnosis
	if err := decoder.Decode(&decoded); err != nil {
		t.Fatalf("strictly decode rendered JSON: %v", err)
	}
}

func TestRenderTextIncludesStableSectionsAndEscapesControls(t *testing.T) {
	t.Parallel()

	diagnosis := validDiagnosis()
	diagnosis.ToolVersion = "v0.1.0\nspoofed\x1b[31m"
	diagnosis.Findings[0].Summary = "Waiting\x1b[31m"
	diagnosis.Findings[0].Limitations = []string{"message parsing is version-sensitive"}
	diagnosis.Findings = append(diagnosis.Findings, v1alpha1.Finding{
		ID:                  "f002",
		Reason:              v1alpha1.ReasonWorkloadSuspended,
		Stage:               v1alpha1.StageControllerHandoff,
		State:               v1alpha1.StageStateWaiting,
		OutcomeContribution: v1alpha1.OutcomeWaiting,
		Severity:            v1alpha1.SeverityWarning,
		Confidence:          v1alpha1.ConfidenceStructured,
		Summary:             "Job remains suspended",
		Explanation:         "The controller handoff has not completed.",
		EvidenceIDs:         []string{"e002"},
		SuggestedCommands:   []string{},
		Limitations:         []string{"controller timing is observed only at snapshot time"},
	})

	output, err := RenderText(diagnosis)
	if err != nil {
		t.Fatalf("RenderText() error = %v", err)
	}
	if !utf8.Valid(output) {
		t.Fatal("RenderText() returned invalid UTF-8")
	}
	if bytes.Contains(output, []byte{0x1b}) {
		t.Fatal("RenderText() emitted a terminal escape byte")
	}
	for _, expected := range []string{
		"JOB DOCTOR\n",
		"SUBJECT\n",
		"LIFECYCLE\n",
		"PRIMARY DIAGNOSIS\n",
		"ADDITIONAL FINDINGS\n",
		"EVIDENCE\n",
		"SAFE NEXT COMMANDS\n",
		"LIMITATIONS\n",
		`Waiting\x1b[31m`,
		`v0.1.0\nspoofed\x1b[31m`,
		"[f002] WARNING WorkloadSuspended",
		"Confidence: structured",
		"Evidence: e002",
		"message parsing is version-sensitive",
		"controller timing is observed only at snapshot time",
	} {
		if !bytes.Contains(output, []byte(expected)) {
			t.Errorf("RenderText() missing %q\n%s", expected, output)
		}
	}
	if !bytes.HasSuffix(output, []byte("\n")) || bytes.HasSuffix(output, []byte("\n\n")) {
		t.Fatalf("RenderText() must end with exactly one newline: %q", output[len(output)-2:])
	}
}

func TestRenderTextTruncatesOnlyEventMessages(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("ł", maxTextEventMessageRunes+1)
	diagnosis := validDiagnosis()
	diagnosis.Evidence[0].RawMessage = long
	diagnosis.Evidence[1].RawMessage = long
	diagnosis.Evidence[1].Category = v1alpha1.EvidenceCategoryEvent

	textOutput, err := RenderText(diagnosis)
	if err != nil {
		t.Fatalf("RenderText() error = %v", err)
	}
	if strings.Count(string(textOutput), truncationMarker) != 1 {
		t.Fatalf("truncation marker count = %d, want 1", strings.Count(string(textOutput), truncationMarker))
	}
	if !strings.Contains(string(textOutput), strings.Repeat("ł", maxTextEventMessageRunes)) {
		t.Fatal("RenderText() did not retain the 400-rune event prefix")
	}

	jsonOutput, err := RenderJSON(diagnosis)
	if err != nil {
		t.Fatalf("RenderJSON() error = %v", err)
	}
	if strings.Count(string(jsonOutput), long) != 2 {
		t.Fatal("RenderJSON() did not preserve both full sanitized messages")
	}
}

func TestRenderRejectsInvalidDocuments(t *testing.T) {
	t.Parallel()

	for name, mutate := range map[string]func(*v1alpha1.Diagnosis){
		"metadata": func(diagnosis *v1alpha1.Diagnosis) { diagnosis.Kind = "Other" },
		"subject":  func(diagnosis *v1alpha1.Diagnosis) { diagnosis.Subject.Name = "" },
		"evidence": func(diagnosis *v1alpha1.Diagnosis) { diagnosis.Findings[0].EvidenceIDs = []string{"missing"} },
		"primary":  func(diagnosis *v1alpha1.Diagnosis) { diagnosis.PrimaryFindingID = "missing" },
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			diagnosis := validDiagnosis()
			mutate(&diagnosis)
			if _, err := RenderText(diagnosis); err == nil {
				t.Fatal("RenderText() accepted an invalid diagnosis")
			}
			if _, err := RenderJSON(diagnosis); err == nil {
				t.Fatal("RenderJSON() accepted an invalid diagnosis")
			}
		})
	}
}

func TestWrite(t *testing.T) {
	t.Parallel()

	diagnosis := validDiagnosis()
	var output bytes.Buffer
	if err := Write(&output, diagnosis, FormatJSON); err != nil {
		t.Fatalf("Write() error = %v", err)
	}
	want, err := RenderJSON(diagnosis)
	if err != nil {
		t.Fatalf("RenderJSON() error = %v", err)
	}
	if !bytes.Equal(output.Bytes(), want) {
		t.Fatal("Write() output differs from RenderJSON()")
	}

	writeErr := errors.New("destination failed")
	if err := Write(errorWriter{err: writeErr}, diagnosis, FormatText); !errors.Is(err, writeErr) {
		t.Fatalf("Write() error = %v, want wrapped destination error", err)
	}
	if err := Write(nil, diagnosis, FormatText); err == nil {
		t.Fatal("Write() accepted a nil writer")
	}
	if err := Write(io.Discard, diagnosis, Format("yaml")); err == nil {
		t.Fatal("Write() accepted an unsupported format")
	}
}

func TestRenderTextHandlesMalformedUTF8(t *testing.T) {
	t.Parallel()

	diagnosis := validDiagnosis()
	diagnosis.Subject.Name = string([]byte{'j', 0xff, 'b'})
	diagnosis.Evidence[0].RawMessage = string([]byte{'m', 0xfe, 's'})
	output, err := RenderText(diagnosis)
	if err != nil {
		t.Fatalf("RenderText() error = %v", err)
	}
	if !utf8.Valid(output) {
		t.Fatal("RenderText() returned invalid UTF-8")
	}
}

func TestRenderTextIgnoresTerminalWidth(t *testing.T) {
	diagnosis := validDiagnosis()
	t.Setenv("COLUMNS", "20")
	narrow, err := RenderText(diagnosis)
	if err != nil {
		t.Fatalf("RenderText() at narrow width: %v", err)
	}
	t.Setenv("COLUMNS", "240")
	wide, err := RenderText(diagnosis)
	if err != nil {
		t.Fatalf("RenderText() at wide width: %v", err)
	}
	if !bytes.Equal(narrow, wide) {
		t.Fatal("RenderText() depends on terminal width")
	}
}

type errorWriter struct {
	err error
}

func (writer errorWriter) Write([]byte) (int, error) {
	return 0, writer.err
}

func cloneDiagnosis(t *testing.T, diagnosis v1alpha1.Diagnosis) v1alpha1.Diagnosis {
	t.Helper()
	data, err := json.Marshal(diagnosis)
	if err != nil {
		t.Fatalf("marshal fixture: %v", err)
	}
	var output v1alpha1.Diagnosis
	if err := json.Unmarshal(data, &output); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	return output
}

func validDiagnosis() v1alpha1.Diagnosis {
	return v1alpha1.Diagnosis{
		APIVersion:    v1alpha1.APIVersion,
		Kind:          v1alpha1.DiagnosisKind,
		SchemaVersion: v1alpha1.SchemaVersion,
		ToolVersion:   "v0.1.0-test",
		GeneratedAt:   "2026-07-13T10:00:00Z",
		Source:        v1alpha1.DiagnosisSourceSnapshot,
		Subject: v1alpha1.ObjectReference{
			APIVersion: "batch/v1",
			Kind:       "Job",
			Namespace:  "research",
			Name:       "train-42",
			UID:        "job-uid",
		},
		RelatedObjects: v1alpha1.RelatedObjects{
			References: []v1alpha1.ObjectReference{{
				APIVersion: "kueue.x-k8s.io/v1beta2",
				Kind:       "Workload",
				Namespace:  "research",
				Name:       "train-42-workload",
				UID:        "workload-uid",
			}},
			PodCount:   0,
			EventCount: 1,
		},
		Outcome:          v1alpha1.OutcomeWaiting,
		CurrentStage:     v1alpha1.StageQuotaReservation,
		PrimaryFindingID: "f001",
		Stages: []v1alpha1.StageAssessment{
			{
				Stage:       v1alpha1.StageSubject,
				State:       v1alpha1.StageStateComplete,
				Reason:      v1alpha1.ReasonSubjectFound,
				Summary:     "The Job was collected.",
				EvidenceIDs: []string{"e001"},
			},
			{
				Stage:       v1alpha1.StageQuotaReservation,
				State:       v1alpha1.StageStateWaiting,
				Reason:      v1alpha1.ReasonWaitingForQuota,
				Summary:     "The Workload is waiting for quota.",
				EvidenceIDs: []string{"e002"},
			},
		},
		Findings: []v1alpha1.Finding{{
			ID:                  "f001",
			Reason:              v1alpha1.ReasonWaitingForQuota,
			Stage:               v1alpha1.StageQuotaReservation,
			State:               v1alpha1.StageStateWaiting,
			OutcomeContribution: v1alpha1.OutcomeWaiting,
			Severity:            v1alpha1.SeverityInfo,
			Confidence:          v1alpha1.ConfidenceStructured,
			Summary:             "The Workload is waiting for quota.",
			Explanation:         "QuotaReserved is not true.",
			EvidenceIDs:         []string{"e002"},
			SuggestedCommands:   []string{"kubectl get workload 'train-42-workload' -n 'research' --"},
			Limitations:         []string{},
		}},
		Evidence: []v1alpha1.Evidence{
			{
				ID:         "e001",
				Source:     v1alpha1.ObjectReference{APIVersion: "batch/v1", Kind: "Job", Namespace: "research", Name: "train-42"},
				Category:   v1alpha1.EvidenceCategoryObservation,
				Field:      "metadata.name",
				Value:      "train-42",
				Confidence: v1alpha1.ConfidenceObserved,
			},
			{
				ID:               "e002",
				Source:           v1alpha1.ObjectReference{APIVersion: "kueue.x-k8s.io/v1beta2", Kind: "Workload", Namespace: "research", Name: "train-42-workload"},
				Category:         v1alpha1.EvidenceCategoryCondition,
				Field:            "status.conditions[QuotaReserved]",
				Value:            "False: Pending <quota>",
				Confidence:       v1alpha1.ConfidenceStructured,
				ObservedAt:       "2026-07-13T09:59:00Z",
				RawReason:        "Pending",
				RawMessage:       "Workload is waiting for quota",
				VersionSensitive: false,
			},
		},
		SuggestedCommands: []string{"kubectl get workload 'train-42-workload' -n 'research' --"},
		Limitations:       []string{"Job Doctor does not simulate kube-scheduler feasibility."},
		Compatibility: v1alpha1.Compatibility{
			KubernetesServerVersion: "v1.36.1",
			KueueAPIVersion:         "kueue.x-k8s.io/v1beta2",
			SnapshotVersion:         v1alpha1.SchemaVersion,
		},
		SnapshotDigest: strings.Repeat("a", 64),
	}
}
