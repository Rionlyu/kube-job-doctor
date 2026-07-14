package diagnose

import (
	"context"
	"fmt"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func BenchmarkDiagnoseLargeSnapshot(b *testing.B) {
	snapshot := baseSnapshotForBenchmark(b)
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if _, err := Diagnose(context.Background(), snapshot, Options{
			Source:      v1alpha1.DiagnosisSourceSnapshot,
			ToolVersion: "v0.1.0-benchmark",
		}); err != nil {
			b.Fatal(err)
		}
	}
}

func baseSnapshotForBenchmark(b *testing.B) v1alpha1.WorkloadSnapshot {
	b.Helper()
	snapshot := baseSnapshotTB(b)
	basePod := snapshot.Pods[0]
	snapshot.Pods = make([]v1alpha1.Pod, 500)
	for index := range snapshot.Pods {
		pod := basePod
		pod.Reference.Name = fmt.Sprintf("train-42-%04d", index)
		pod.Reference.UID = fmt.Sprintf("pod-uid-%04d", index)
		snapshot.Pods[index] = pod
	}
	snapshot.Events = make([]v1alpha1.Event, 2000)
	for index := range snapshot.Events {
		pod := snapshot.Pods[index%len(snapshot.Pods)]
		snapshot.Events[index] = v1alpha1.Event{
			Reference: v1alpha1.ObjectReference{
				APIVersion: "v1", Kind: "Event", Namespace: "research",
				Name: fmt.Sprintf("normal-%04d", index), UID: fmt.Sprintf("event-uid-%04d", index),
			},
			InvolvedObject:      pod.Reference,
			Type:                "Normal",
			Reason:              "Scheduled",
			Message:             "Successfully assigned research/" + pod.Reference.Name,
			Count:               1,
			ObservedTime:        "2026-07-13T08:00:00Z",
			ReportingController: "default-scheduler",
		}
	}
	snapshot.Resolution.EventsState = v1alpha1.ResolutionFound
	return resealTB(b, snapshot)
}
