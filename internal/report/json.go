package report

import (
	"bytes"
	"encoding/json"
	"fmt"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// RenderJSON returns an indented deterministic v1alpha1 Diagnosis document.
func RenderJSON(diagnosis v1alpha1.Diagnosis) ([]byte, error) {
	prepared, err := prepare(diagnosis)
	if err != nil {
		return nil, err
	}
	var output bytes.Buffer
	encoder := json.NewEncoder(&output)
	encoder.SetIndent("", "  ")
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(prepared); err != nil {
		return nil, fmt.Errorf("encode diagnosis JSON: %w", err)
	}
	return output.Bytes(), nil
}
