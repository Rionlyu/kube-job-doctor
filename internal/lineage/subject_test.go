package lineage

import "testing"

func TestParseSubject(t *testing.T) {
	tests := []struct {
		input    string
		resource string
		kind     string
		name     string
		wantErr  bool
	}{
		{"job/train-42", "job", "Job", "train-42", false},
		{"jobs/train-42", "job", "Job", "train-42", false},
		{"jobs.batch/train-42", "job", "Job", "train-42", false},
		{"workload/train-42", "workload", "Workload", "train-42", false},
		{"workloads/train-42", "workload", "Workload", "train-42", false},
		{"workloads.kueue.x-k8s.io/train-42", "workload", "Workload", "train-42", false},
		{"", "", "", "", true},
		{"job", "", "", "", true},
		{"job/", "", "", "", true},
		{"/name", "", "", "", true},
		{"pod/name", "", "", "", true},
		{"Job/name", "", "", "", true},
		{"job/name/extra", "", "", "", true},
		{"job/Uppercase", "", "", "", true},
	}
	for _, test := range tests {
		t.Run(test.input, func(t *testing.T) {
			got, err := ParseSubject(test.input)
			if test.wantErr {
				if err == nil {
					t.Fatalf("ParseSubject(%q) succeeded: %#v", test.input, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseSubject(%q): %v", test.input, err)
			}
			if got.Resource != test.resource || got.Kind != test.kind || got.Name != test.name {
				t.Fatalf("ParseSubject(%q) = %#v", test.input, got)
			}
			if got.String() != test.resource+"/"+test.name {
				t.Fatalf("String() = %q", got.String())
			}
		})
	}
}

func FuzzParseSubject(f *testing.F) {
	f.Add("job/train-42")
	f.Add("workloads.kueue.x-k8s.io/example")
	f.Add("")
	f.Fuzz(func(t *testing.T, value string) {
		subject, err := ParseSubject(value)
		if err != nil {
			return
		}
		reparsed, err := ParseSubject(subject.String())
		if err != nil {
			t.Fatalf("canonical subject %q cannot be reparsed: %v", subject.String(), err)
		}
		if reparsed != subject {
			t.Fatalf("canonical reparse differs: got %#v, want %#v", reparsed, subject)
		}
	})
}
