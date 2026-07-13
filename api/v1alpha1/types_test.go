package v1alpha1

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestLifecycleStages(t *testing.T) {
	want := []LifecycleStage{
		StageSubject,
		StageWorkloadCreation,
		StageQueueResolution,
		StageQuotaReservation,
		StageAdmissionChecks,
		StageControllerHandoff,
		StagePodScheduling,
		StageContainerStartup,
		StageRunning,
		StageTerminal,
	}
	if got := LifecycleStages(); !reflect.DeepEqual(got, want) {
		t.Fatalf("LifecycleStages() = %#v, want %#v", got, want)
	}
}

func TestPublicDocumentsHaveStableTypeMetadata(t *testing.T) {
	snapshot := WorkloadSnapshot{APIVersion: APIVersion, Kind: SnapshotKind, SchemaVersion: SchemaVersion}
	diagnosis := Diagnosis{APIVersion: APIVersion, Kind: DiagnosisKind, SchemaVersion: SchemaVersion}

	for name, value := range map[string]any{"snapshot": snapshot, "diagnosis": diagnosis} {
		data, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("%s: marshal: %v", name, err)
		}
		var got struct {
			APIVersion    string `json:"apiVersion"`
			Kind          string `json:"kind"`
			SchemaVersion string `json:"schemaVersion"`
		}
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatalf("%s: unmarshal metadata: %v", name, err)
		}
		if got.APIVersion != APIVersion || got.SchemaVersion != SchemaVersion {
			t.Fatalf("%s: metadata = %#v", name, got)
		}
	}
}

func TestObjectReferenceOmitsClusterEndpointByConstruction(t *testing.T) {
	typ := reflect.TypeFor[ObjectReference]()
	for _, forbidden := range []string{"Server", "Host", "URL", "Cluster"} {
		if _, ok := typ.FieldByName(forbidden); ok {
			t.Fatalf("ObjectReference unexpectedly contains %s", forbidden)
		}
	}
}
