// Package report renders deterministic Job Doctor diagnosis documents.
package report

import (
	"bytes"
	"errors"
	"fmt"
	"io"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
	"github.com/Rionlyu/kube-job-doctor/internal/evidence"
)

// Format identifies a supported report representation.
type Format string

const (
	// FormatText is Job Doctor's stable human-readable report.
	FormatText Format = "text"
	// FormatJSON is the stable api/v1alpha1 Diagnosis document.
	FormatJSON Format = "json"
)

// ParseFormat validates a CLI report format.
func ParseFormat(value string) (Format, error) {
	switch Format(value) {
	case FormatText:
		return FormatText, nil
	case FormatJSON:
		return FormatJSON, nil
	default:
		return "", fmt.Errorf("unsupported report format %q (expected text or json)", value)
	}
}

// Write renders a complete report before writing it, so renderer errors never
// leave a partial document in the destination.
func Write(writer io.Writer, diagnosis v1alpha1.Diagnosis, format Format) error {
	if writer == nil {
		return errors.New("report writer is nil")
	}
	var (
		data []byte
		err  error
	)
	switch format {
	case FormatText:
		data, err = RenderText(diagnosis)
	case FormatJSON:
		data, err = RenderJSON(diagnosis)
	default:
		return fmt.Errorf("unsupported report format %q", format)
	}
	if err != nil {
		return err
	}
	if _, err := io.Copy(writer, bytes.NewReader(data)); err != nil {
		return fmt.Errorf("write %s report: %w", format, err)
	}
	return nil
}

func prepare(diagnosis v1alpha1.Diagnosis) (v1alpha1.Diagnosis, error) {
	if diagnosis.APIVersion != v1alpha1.APIVersion || diagnosis.Kind != v1alpha1.DiagnosisKind ||
		diagnosis.SchemaVersion != v1alpha1.SchemaVersion {
		return v1alpha1.Diagnosis{}, errors.New("invalid Job Doctor diagnosis type metadata")
	}
	if diagnosis.ToolVersion == "" || diagnosis.GeneratedAt == "" || diagnosis.Subject.Kind == "" ||
		diagnosis.Subject.Name == "" {
		return v1alpha1.Diagnosis{}, errors.New("diagnosis is missing required report metadata")
	}
	if err := evidence.ValidateLinks(diagnosis); err != nil {
		return v1alpha1.Diagnosis{}, fmt.Errorf("validate diagnosis: %w", err)
	}
	return normalize(diagnosis), nil
}

func normalize(input v1alpha1.Diagnosis) v1alpha1.Diagnosis {
	output := input
	output.RelatedObjects.References = cloneOrEmpty(input.RelatedObjects.References)
	output.Stages = cloneOrEmpty(input.Stages)
	for index := range output.Stages {
		output.Stages[index].EvidenceIDs = cloneOrEmpty(output.Stages[index].EvidenceIDs)
	}
	output.Findings = cloneOrEmpty(input.Findings)
	for index := range output.Findings {
		output.Findings[index].EvidenceIDs = cloneOrEmpty(output.Findings[index].EvidenceIDs)
		output.Findings[index].SuggestedCommands = cloneOrEmpty(output.Findings[index].SuggestedCommands)
		output.Findings[index].Limitations = cloneOrEmpty(output.Findings[index].Limitations)
	}
	output.Evidence = cloneOrEmpty(input.Evidence)
	output.SuggestedCommands = cloneOrEmpty(input.SuggestedCommands)
	output.Limitations = cloneOrEmpty(input.Limitations)
	return output
}

func cloneOrEmpty[T any](input []T) []T {
	if len(input) == 0 {
		return []T{}
	}
	return append([]T{}, input...)
}
