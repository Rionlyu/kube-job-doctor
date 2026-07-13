package diagnose

import (
	"fmt"
	"strings"

	v1alpha1 "github.com/Rionlyu/queueflight/api/v1alpha1"
	"github.com/Rionlyu/queueflight/internal/safecommand"
)

func (e *engine) observation(
	source v1alpha1.ObjectReference,
	category v1alpha1.EvidenceCategory,
	field, value string,
	confidence v1alpha1.Confidence,
) string {
	return e.evidence.Add(v1alpha1.Evidence{
		Source:     source,
		Category:   category,
		Field:      field,
		Value:      value,
		Confidence: confidence,
		ObservedAt: e.snapshot.CollectionTime,
	})
}

func (e *engine) conditionEvidence(
	source v1alpha1.ObjectReference,
	condition v1alpha1.Condition,
) string {
	return e.evidence.Add(v1alpha1.Evidence{
		Source:     source,
		Category:   v1alpha1.EvidenceCategoryCondition,
		Field:      "status.conditions[type=" + condition.Type + "]",
		Value:      condition.Status,
		Confidence: v1alpha1.ConfidenceStructured,
		ObservedAt: condition.LastTransitionTime,
		RawReason:  condition.Reason,
		RawMessage: condition.Message,
	})
}

func (e *engine) conditionMessageEvidence(
	source v1alpha1.ObjectReference,
	condition v1alpha1.Condition,
) string {
	return e.evidence.Add(v1alpha1.Evidence{
		Source:           source,
		Category:         v1alpha1.EvidenceCategoryCondition,
		Field:            "status.conditions[type=" + condition.Type + "].message",
		Value:            condition.Message,
		Confidence:       v1alpha1.ConfidenceMessageDerived,
		ObservedAt:       condition.LastTransitionTime,
		RawReason:        condition.Reason,
		RawMessage:       condition.Message,
		VersionSensitive: true,
	})
}

func (e *engine) eventEvidence(event v1alpha1.Event, confidence v1alpha1.Confidence) string {
	key := eventKey(event)
	if id, ok := e.events[key]; ok {
		return id
	}
	id := e.evidence.Add(v1alpha1.Evidence{
		Source:           event.Reference,
		Category:         v1alpha1.EvidenceCategoryEvent,
		Field:            "reason/message",
		Value:            event.Reason,
		Confidence:       confidence,
		ObservedAt:       event.ObservedTime,
		RawReason:        event.Reason,
		RawMessage:       event.Message,
		VersionSensitive: confidence == v1alpha1.ConfidenceMessageDerived,
	})
	e.events[key] = id
	return id
}

func (e *engine) preserveEvents() {
	for _, event := range e.snapshot.Events {
		confidence := v1alpha1.ConfidenceObserved
		if event.Reason == "FailedScheduling" {
			confidence = v1alpha1.ConfidenceMessageDerived
		}
		e.eventEvidence(event, confidence)
	}
}

func eventKey(event v1alpha1.Event) string {
	return event.Reference.APIVersion + "\x00" + event.Reference.Kind + "\x00" +
		event.Reference.Namespace + "\x00" + event.Reference.Name + "\x00" +
		event.Reference.UID + "\x00" + event.ObservedTime + "\x00" + event.Reason
}

func findCondition(conditions []v1alpha1.Condition, conditionType string) (v1alpha1.Condition, bool) {
	var found v1alpha1.Condition
	ok := false
	for _, condition := range conditions {
		if condition.Type != conditionType {
			continue
		}
		if !ok || condition.LastTransitionTime >= found.LastTransitionTime {
			found = condition
			ok = true
		}
	}
	return found, ok
}

func conditionTrue(condition v1alpha1.Condition) bool {
	return strings.EqualFold(condition.Status, "True")
}

func conditionFalse(condition v1alpha1.Condition) bool {
	return strings.EqualFold(condition.Status, "False")
}

func conditionCurrentForGeneration(condition v1alpha1.Condition, generation int64) bool {
	return condition.ObservedGeneration == nil || *condition.ObservedGeneration == generation
}

func (e *engine) staleWorkloadConditionEvidence(condition v1alpha1.Condition) string {
	observedGeneration := "absent"
	if condition.ObservedGeneration != nil {
		observedGeneration = fmt.Sprintf("%d", *condition.ObservedGeneration)
	}
	id := e.evidence.Add(v1alpha1.Evidence{
		Source:     e.snapshot.Workload.Reference,
		Category:   v1alpha1.EvidenceCategoryCondition,
		Field:      "status.conditions[type=" + condition.Type + "].observedGeneration/workload.generation",
		Value:      observedGeneration + "/" + fmt.Sprintf("%d", e.snapshot.Workload.Generation),
		Confidence: v1alpha1.ConfidenceStructured,
		ObservedAt: condition.LastTransitionTime,
		RawReason:  condition.Reason,
		RawMessage: condition.Message,
	})
	e.addLimitation(
		"One or more Kueue conditions were observed for a different Workload generation and were not treated as current state.",
	)
	return id
}

func (e *engine) addLimitation(limitation string) {
	for _, existing := range e.report.Limitations {
		if existing == limitation {
			return
		}
	}
	e.report.Limitations = append(e.report.Limitations, limitation)
}

func objectCommands(reference v1alpha1.ObjectReference) []string {
	if reference.Name == "" {
		return []string{}
	}
	command := safecommand.GetYAML(reference)
	if command == "" {
		return []string{}
	}
	return []string{command}
}

func podCommands(pod v1alpha1.Pod) []string {
	commands := []string{}
	if command := safecommand.DescribePod(pod.Reference); command != "" {
		commands = append(commands, command)
	}
	if pod.Reference.UID != "" {
		commands = append(commands, safecommand.EventsForUID(pod.Reference.Namespace, pod.Reference.UID))
	}
	return commands
}

func inactive(
	conditions []v1alpha1.Condition,
	conditionType string,
	stopPolicy string,
) (v1alpha1.Condition, bool, bool) {
	condition, ok := findCondition(conditions, conditionType)
	if stopPolicy != "" && stopPolicy != "None" {
		if !ok {
			condition = v1alpha1.Condition{
				Type: conditionType, Status: "False", Reason: "Stopped",
				Message: "stopPolicy=" + stopPolicy,
			}
		}
		return condition, true, true
	}
	if !ok {
		return v1alpha1.Condition{}, false, false
	}
	return condition, conditionFalse(condition), true
}

func conditionExplanation(prefix string, condition v1alpha1.Condition) string {
	if condition.Reason == "" && condition.Message == "" {
		return prefix
	}
	if condition.Message == "" {
		return fmt.Sprintf("%s Upstream reason: %s.", prefix, condition.Reason)
	}
	if condition.Reason == "" {
		return prefix + " Upstream message is preserved in evidence."
	}
	return fmt.Sprintf("%s Upstream reason: %s; its message is preserved in evidence.", prefix, condition.Reason)
}
