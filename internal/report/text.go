package report

import (
	"fmt"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// RenderText returns Job Doctor's stable terminal-width-independent report.
func RenderText(diagnosis v1alpha1.Diagnosis) ([]byte, error) {
	prepared, err := prepare(diagnosis)
	if err != nil {
		return nil, err
	}
	primary, ok := findPrimary(prepared)
	if !ok {
		return nil, fmt.Errorf("primary finding %q is missing", prepared.PrimaryFindingID)
	}

	var output strings.Builder
	line(&output, "JOB DOCTOR")
	field(&output, "Version", prepared.ToolVersion, 17)
	field(&output, "Source", string(prepared.Source), 17)
	field(&output, "Evidence time", prepared.GeneratedAt, 17)
	if prepared.SnapshotDigest != "" {
		field(&output, "Snapshot digest", "sha256:"+prepared.SnapshotDigest, 17)
	}
	blank(&output)

	line(&output, "SUBJECT")
	field(&output, "Kind", display(prepared.Subject.Kind), 11)
	field(&output, "Namespace", displayOrDash(prepared.Subject.Namespace), 11)
	field(&output, "Name", display(prepared.Subject.Name), 11)
	field(&output, "Outcome", strings.ToUpper(string(prepared.Outcome)), 11)
	field(&output, "Stage", string(prepared.CurrentStage), 11)
	field(&output, "Related", fmt.Sprintf(
		"%d objects, %d Pods, %d Events",
		len(prepared.RelatedObjects.References),
		prepared.RelatedObjects.PodCount,
		prepared.RelatedObjects.EventCount,
	), 11)
	blank(&output)

	line(&output, "LIFECYCLE")
	line(&output, fmt.Sprintf("  %-21s %-12s %s", "STAGE", "STATE", "REASON"))
	for _, assessment := range prepared.Stages {
		reason := string(assessment.Reason)
		if assessment.State == v1alpha1.StageStateNotStarted {
			reason = "-"
		}
		line(&output, fmt.Sprintf(
			"  %-21s %-12s %s",
			assessment.Stage,
			assessment.State,
			reason,
		))
	}
	blank(&output)

	line(&output, "PRIMARY DIAGNOSIS")
	field(&output, "Finding", primary.ID, 13)
	field(&output, "Reason", string(primary.Reason), 13)
	field(&output, "Summary", display(primary.Summary), 13)
	field(&output, "Explanation", display(primary.Explanation), 13)
	field(&output, "Confidence", string(primary.Confidence), 13)
	field(&output, "Evidence", strings.Join(primary.EvidenceIDs, ", "), 13)
	blank(&output)

	line(&output, "ADDITIONAL FINDINGS")
	additional := additionalFindings(prepared)
	if len(additional) == 0 {
		line(&output, "  None.")
	} else {
		for _, finding := range additional {
			line(&output, fmt.Sprintf(
				"  [%s] %s %s (%s/%s)",
				display(finding.ID),
				strings.ToUpper(string(finding.Severity)),
				finding.Reason,
				finding.Stage,
				finding.State,
			))
			line(&output, "    "+display(finding.Summary))
			line(&output, "    "+display(finding.Explanation))
			line(&output, "    Confidence: "+string(finding.Confidence))
			line(&output, "    Evidence: "+strings.Join(finding.EvidenceIDs, ", "))
		}
	}
	blank(&output)

	line(&output, "EVIDENCE")
	if len(prepared.Evidence) == 0 {
		line(&output, "  None.")
	} else {
		for index, item := range prepared.Evidence {
			line(&output, fmt.Sprintf("  [%s] %s", display(item.ID), displayReference(item.Source)))
			evidenceField(&output, "Category", string(item.Category))
			evidenceField(&output, "Field", item.Field)
			evidenceField(&output, "Value", item.Value)
			evidenceField(&output, "Confidence", string(item.Confidence))
			if item.ObservedAt != "" {
				evidenceField(&output, "Observed", item.ObservedAt)
			}
			if item.RawReason != "" {
				evidenceField(&output, "Reason", item.RawReason)
			}
			if item.RawMessage != "" {
				message := item.RawMessage
				if item.Category == v1alpha1.EvidenceCategoryEvent {
					message = truncateEventMessage(message)
				}
				evidenceField(&output, "Message", message)
			}
			if item.VersionSensitive {
				evidenceField(&output, "Version-sensitive", "yes")
			}
			if index+1 < len(prepared.Evidence) {
				blank(&output)
			}
		}
	}
	blank(&output)

	line(&output, "SAFE NEXT COMMANDS")
	if len(prepared.SuggestedCommands) == 0 {
		line(&output, "  None.")
	} else {
		for _, command := range prepared.SuggestedCommands {
			line(&output, "  $ "+display(command))
		}
	}
	blank(&output)

	line(&output, "LIMITATIONS")
	limitations := combinedLimitations(prepared)
	if len(limitations) == 0 {
		line(&output, "  None.")
	} else {
		for _, limitation := range limitations {
			line(&output, "  - "+display(limitation))
		}
	}

	return []byte(output.String()), nil
}

func findPrimary(diagnosis v1alpha1.Diagnosis) (v1alpha1.Finding, bool) {
	for _, finding := range diagnosis.Findings {
		if finding.ID == diagnosis.PrimaryFindingID {
			return finding, true
		}
	}
	return v1alpha1.Finding{}, false
}

func additionalFindings(diagnosis v1alpha1.Diagnosis) []v1alpha1.Finding {
	output := []v1alpha1.Finding{}
	for _, finding := range diagnosis.Findings {
		if finding.ID == diagnosis.PrimaryFindingID || finding.Severity == v1alpha1.SeverityInfo {
			continue
		}
		output = append(output, finding)
	}
	return output
}

func combinedLimitations(diagnosis v1alpha1.Diagnosis) []string {
	seen := make(map[string]struct{})
	output := []string{}
	appendUnique := func(value string) {
		if value == "" {
			return
		}
		if _, ok := seen[value]; ok {
			return
		}
		seen[value] = struct{}{}
		output = append(output, value)
	}
	for _, limitation := range diagnosis.Limitations {
		appendUnique(limitation)
	}
	for _, finding := range diagnosis.Findings {
		for _, limitation := range finding.Limitations {
			appendUnique(limitation)
		}
	}
	return output
}

func displayReference(reference v1alpha1.ObjectReference) string {
	parts := []string{display(reference.Kind)}
	if reference.Namespace != "" {
		parts = append(parts, display(reference.Namespace))
	}
	parts = append(parts, display(reference.Name))
	return strings.Join(parts, "/")
}

func display(value string) string {
	if !utf8.ValidString(value) {
		return strconv.QuoteToGraphic(value)
	}
	for _, character := range value {
		if unicode.IsControl(character) {
			return strconv.QuoteToGraphic(value)
		}
	}
	return value
}

func displayOrDash(value string) string {
	if value == "" {
		return "-"
	}
	return display(value)
}

func evidenceField(output *strings.Builder, name, value string) {
	line(output, fmt.Sprintf("    %-18s %s", name+":", strconv.QuoteToGraphic(value)))
}

func field(output *strings.Builder, name, value string, width int) {
	line(output, fmt.Sprintf("  %-*s %s", width, name+":", display(value)))
}

func line(output *strings.Builder, value string) {
	output.WriteString(value)
	output.WriteByte('\n')
}

func blank(output *strings.Builder) {
	output.WriteByte('\n')
}
