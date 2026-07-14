package schemas_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"

	jsonschema "github.com/santhosh-tekuri/jsonschema/v6"
)

const (
	snapshotSchemaFile  = "queueflight.snapshot.v1alpha1.schema.json"
	diagnosisSchemaFile = "queueflight.diagnosis.v1alpha1.schema.json"
	snapshotSchemaID    = "https://queueflight.dev/schemas/queueflight.snapshot.v1alpha1.schema.json"
	diagnosisSchemaID   = "https://queueflight.dev/schemas/queueflight.diagnosis.v1alpha1.schema.json"
)

type compiledSchemas struct {
	snapshot  *jsonschema.Schema
	diagnosis *jsonschema.Schema
}

func TestSchemasCompileAndValidateGoldens(t *testing.T) {
	t.Parallel()
	schemas := compileSchemas(t)

	root := filepath.Join("..", "testdata", "scenarios")
	entries, err := os.ReadDir(root)
	if err != nil {
		t.Fatalf("read scenarios: %v", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		name := entry.Name()
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			validateFile(t, schemas.snapshot, filepath.Join(root, name, "snapshot.json"))
			validateFile(t, schemas.diagnosis, filepath.Join(root, name, "diagnosis.json"))
		})
	}
}

func TestSnapshotSchemaRejectsContractViolations(t *testing.T) {
	t.Parallel()
	schema := compileSchemas(t).snapshot
	base := readDocument(t, filepath.Join("..", "testdata", "scenarios", "pod-unschedulable", "snapshot.json"))

	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{name: "missing required field", mutate: func(doc map[string]any) { delete(doc, "kind") }},
		{name: "unknown field", mutate: func(doc map[string]any) { doc["rawObject"] = map[string]any{} }},
		{name: "bad timestamp", mutate: func(doc map[string]any) { doc["collectionTime"] = "yesterday" }},
		{name: "bad digest shape", mutate: func(doc map[string]any) { doc["digest"] = "sha256:abc" }},
		{name: "wrong Kueue API", mutate: func(doc map[string]any) { doc["kueueApiVersion"] = "kueue.x-k8s.io/v1beta1" }},
		{name: "unsupported subject", mutate: func(doc map[string]any) { doc["subject"].(map[string]any)["kind"] = "Pod" }},
		{name: "subject without namespace", mutate: func(doc map[string]any) { delete(doc["subject"].(map[string]any), "namespace") }},
		{name: "raw source context", mutate: func(doc map[string]any) { doc["sourceContext"] = "production-cluster" }},
		{name: "raw image", mutate: func(doc map[string]any) {
			pod := doc["pods"].([]any)[0].(map[string]any)
			container := pod["scheduling"].(map[string]any)["containers"].([]any)[0].(map[string]any)
			container["imageDigest"] = "private.registry/team/image:secret"
		}},
		{name: "raw hostname selector", mutate: func(doc map[string]any) {
			job := doc["job"].(map[string]any)
			job["podTemplate"].(map[string]any)["nodeSelector"] = []any{map[string]any{
				"key": "kubernetes.io/hostname", "value": "private-worker-42.internal",
			}}
		}},
		{name: "raw ResourceFlavor hostname label", mutate: func(doc map[string]any) {
			flavor := doc["resourceFlavors"].([]any)[0].(map[string]any)
			flavor["nodeLabels"] = []any{map[string]any{
				"key": "example.com/HOSTNAME", "value": "private-worker-42.internal",
			}}
		}},
		{name: "raw waiting message", mutate: func(doc map[string]any) {
			pod := doc["pods"].([]any)[0].(map[string]any)
			status := pod["containerStatuses"].([]any)[0].(map[string]any)
			status["waitingMessage"] = "registry credentials rejected"
		}},
		{name: "raw redacted Event", mutate: func(doc map[string]any) {
			event := doc["events"].([]any)[0].(map[string]any)
			event["messageRedacted"] = true
			event["message"] = "sensitive scheduler text"
		}},
		{name: "workload state conflicts with object", mutate: func(doc map[string]any) {
			doc["resolution"].(map[string]any)["workloadState"] = "absent"
		}},
		{name: "queue name conflicts with none", mutate: func(doc map[string]any) {
			resolution := doc["resolution"].(map[string]any)
			resolution["queueNameSource"] = "none"
		}},
		{name: "ambiguous workload without candidates", mutate: func(doc map[string]any) {
			delete(doc, "workload")
			resolution := doc["resolution"].(map[string]any)
			resolution["workloadState"] = "ambiguous"
			resolution["workloadCandidates"] = []any{}
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := cloneDocument(t, base)
			test.mutate(document)
			if err := schema.Validate(document); err == nil {
				t.Fatal("schema accepted invalid snapshot")
			}
		})
	}
}

func TestSnapshotSchemaAcceptsRedactedHostnameMarkers(t *testing.T) {
	t.Parallel()
	schema := compileSchemas(t).snapshot
	document := readDocument(t, filepath.Join("..", "testdata", "scenarios", "pod-unschedulable", "snapshot.json"))
	job := document["job"].(map[string]any)
	job["podTemplate"].(map[string]any)["nodeSelector"] = []any{map[string]any{
		"key": "kubernetes.io/hostname", "value": "redacted:sha256:0123456789abcdef",
	}}
	flavor := document["resourceFlavors"].([]any)[0].(map[string]any)
	flavor["nodeLabels"] = []any{map[string]any{
		"key": "example.com/HOSTNAME", "value": "redacted:sha256:fedcba9876543210",
	}}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("schema rejected sanitized hostname markers: %v", err)
	}
}

func TestSnapshotSchemaAllowsNegativeTolerationSeconds(t *testing.T) {
	t.Parallel()
	schema := compileSchemas(t).snapshot
	document := readDocument(t, filepath.Join("..", "testdata", "scenarios", "pod-unschedulable", "snapshot.json"))
	flavor := document["resourceFlavors"].([]any)[0].(map[string]any)
	flavor["tolerations"] = []any{map[string]any{
		"key": "example", "operator": "Exists", "effect": "NoExecute", "tolerationSeconds": json.Number("-1"),
	}}
	if err := schema.Validate(document); err != nil {
		t.Fatalf("schema rejected a Kubernetes-valid negative tolerationSeconds: %v", err)
	}
}

func TestDiagnosisSchemaRejectsContractViolations(t *testing.T) {
	t.Parallel()
	schema := compileSchemas(t).diagnosis
	base := readDocument(t, filepath.Join("..", "testdata", "scenarios", "pod-unschedulable", "diagnosis.json"))

	tests := []struct {
		name   string
		mutate func(map[string]any)
	}{
		{name: "missing required field", mutate: func(doc map[string]any) { delete(doc, "kind") }},
		{name: "unknown outcome", mutate: func(doc map[string]any) { doc["outcome"] = "probably-blocked" }},
		{name: "bad generated timestamp", mutate: func(doc map[string]any) { doc["generatedAt"] = "yesterday" }},
		{name: "empty findings", mutate: func(doc map[string]any) { doc["findings"] = []any{} }},
		{name: "missing finding evidence", mutate: func(doc map[string]any) {
			doc["findings"].([]any)[0].(map[string]any)["evidenceIds"] = []any{}
		}},
		{name: "missing lifecycle stage", mutate: func(doc map[string]any) {
			stages := doc["stages"].([]any)
			doc["stages"] = stages[:len(stages)-1]
		}},
		{name: "lifecycle stages out of order", mutate: func(doc map[string]any) {
			stages := doc["stages"].([]any)
			stages[0], stages[1] = stages[1], stages[0]
		}},
		{name: "message-derived evidence not version sensitive", mutate: func(doc map[string]any) {
			for _, raw := range doc["evidence"].([]any) {
				evidence := raw.(map[string]any)
				if evidence["confidence"] == "message-derived" {
					evidence["versionSensitive"] = false
					return
				}
			}
			t.Fatal("fixture contains no message-derived evidence")
		}},
		{name: "snapshot source without digest", mutate: func(doc map[string]any) { delete(doc, "snapshotDigest") }},
		{name: "snapshot source without version", mutate: func(doc map[string]any) {
			delete(doc["compatibility"].(map[string]any), "snapshotVersion")
		}},
		{name: "wrong compatibility Kueue API", mutate: func(doc map[string]any) {
			doc["compatibility"].(map[string]any)["kueueApiVersion"] = "v1beta1"
		}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			document := cloneDocument(t, base)
			test.mutate(document)
			if err := schema.Validate(document); err == nil {
				t.Fatal("schema accepted invalid diagnosis")
			}
		})
	}
}

func compileSchemas(t *testing.T) compiledSchemas {
	t.Helper()
	compiler := jsonschema.NewCompiler()
	compiler.DefaultDraft(jsonschema.Draft2020)
	compiler.AssertFormat()
	for _, item := range []struct {
		id   string
		file string
	}{{snapshotSchemaID, snapshotSchemaFile}, {diagnosisSchemaID, diagnosisSchemaFile}} {
		document := readJSON(t, item.file)
		if err := compiler.AddResource(item.id, document); err != nil {
			t.Fatalf("add schema %s: %v", item.file, err)
		}
	}
	snapshot, err := compiler.Compile(snapshotSchemaID)
	if err != nil {
		t.Fatalf("compile snapshot schema: %v", err)
	}
	diagnosis, err := compiler.Compile(diagnosisSchemaID)
	if err != nil {
		t.Fatalf("compile diagnosis schema: %v", err)
	}
	return compiledSchemas{snapshot: snapshot, diagnosis: diagnosis}
}

func validateFile(t *testing.T, schema *jsonschema.Schema, path string) {
	t.Helper()
	document := readJSON(t, path)
	if err := schema.Validate(document); err != nil {
		t.Fatalf("validate %s: %v", path, err)
	}
}

func readDocument(t *testing.T, path string) map[string]any {
	t.Helper()
	document := readJSON(t, path)
	object, ok := document.(map[string]any)
	if !ok {
		t.Fatalf("%s is not a JSON object", path)
	}
	return object
}

func readJSON(t *testing.T, path string) any {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode %s: %v", path, err)
	}
	return document
}

func cloneDocument(t *testing.T, input map[string]any) map[string]any {
	t.Helper()
	data, err := json.Marshal(input)
	if err != nil {
		t.Fatalf("clone marshal: %v", err)
	}
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("clone decode: %v", err)
	}
	return document.(map[string]any)
}

func TestScenarioDirectoryNamesAreStable(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(filepath.Join("..", "testdata", "scenarios"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() {
			names = append(names, entry.Name())
		}
	}
	sort.Strings(names)
	want := []string{
		"admission-check-rejected", "completed-job", "image-pull-failure",
		"localqueue-missing", "pod-unschedulable", "waiting-for-quota",
	}
	if len(names) != len(want) {
		t.Fatalf("scenario names = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("scenario names = %v, want %v", names, want)
		}
	}
}
