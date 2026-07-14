// Package evidence creates deterministic evidence IDs and validates links.
package evidence

import (
	"errors"
	"fmt"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// Builder assigns evidence IDs in deterministic insertion order.
type Builder struct {
	items []v1alpha1.Evidence
}

// Add appends one evidence record and returns its stable local ID.
func (b *Builder) Add(item v1alpha1.Evidence) string {
	item.ID = fmt.Sprintf("e%03d", len(b.items)+1)
	b.items = append(b.items, item)
	return item.ID
}

// Items returns a copy of the ordered evidence.
func (b *Builder) Items() []v1alpha1.Evidence {
	out := make([]v1alpha1.Evidence, len(b.items))
	copy(out, b.items)
	return out
}

// ValidateLinks verifies every evidence reference and the primary finding.
func ValidateLinks(diagnosis v1alpha1.Diagnosis) error {
	evidenceIDs := make(map[string]struct{}, len(diagnosis.Evidence))
	for _, item := range diagnosis.Evidence {
		if item.ID == "" {
			return errors.New("evidence ID is empty")
		}
		if _, exists := evidenceIDs[item.ID]; exists {
			return fmt.Errorf("duplicate evidence ID %q", item.ID)
		}
		evidenceIDs[item.ID] = struct{}{}
	}
	findingIDs := make(map[string]struct{}, len(diagnosis.Findings))
	for _, finding := range diagnosis.Findings {
		if finding.ID == "" {
			return errors.New("finding ID is empty")
		}
		if _, exists := findingIDs[finding.ID]; exists {
			return fmt.Errorf("duplicate finding ID %q", finding.ID)
		}
		findingIDs[finding.ID] = struct{}{}
		if len(finding.EvidenceIDs) == 0 {
			return fmt.Errorf("finding %s has no evidence", finding.ID)
		}
		if err := validateIDs("finding "+finding.ID, finding.EvidenceIDs, evidenceIDs); err != nil {
			return err
		}
	}
	if _, ok := findingIDs[diagnosis.PrimaryFindingID]; !ok {
		return fmt.Errorf("primary finding %q does not exist", diagnosis.PrimaryFindingID)
	}
	for _, stage := range diagnosis.Stages {
		if err := validateIDs("stage "+string(stage.Stage), stage.EvidenceIDs, evidenceIDs); err != nil {
			return err
		}
	}
	return nil
}

func validateIDs(owner string, ids []string, available map[string]struct{}) error {
	for _, id := range ids {
		if _, ok := available[id]; !ok {
			return fmt.Errorf("%s references missing evidence %q", owner, id)
		}
	}
	return nil
}
