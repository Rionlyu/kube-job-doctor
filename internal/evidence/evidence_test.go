package evidence

import (
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestBuilderAndValidateLinks(t *testing.T) {
	var builder Builder
	first := builder.Add(v1alpha1.Evidence{Field: "one"})
	second := builder.Add(v1alpha1.Evidence{Field: "two"})
	if first != "e001" || second != "e002" {
		t.Fatalf("IDs = %q, %q", first, second)
	}
	diagnosis := v1alpha1.Diagnosis{
		PrimaryFindingID: "f001",
		Evidence:         builder.Items(),
		Findings: []v1alpha1.Finding{{
			ID: "f001", EvidenceIDs: []string{first, second},
		}},
		Stages: []v1alpha1.StageAssessment{{
			Stage: v1alpha1.StageSubject, EvidenceIDs: []string{first},
		}},
	}
	if err := ValidateLinks(diagnosis); err != nil {
		t.Fatalf("ValidateLinks() error = %v", err)
	}
	diagnosis.Findings[0].EvidenceIDs = []string{"missing"}
	if err := ValidateLinks(diagnosis); err == nil {
		t.Fatal("ValidateLinks() accepted missing evidence")
	}
}
