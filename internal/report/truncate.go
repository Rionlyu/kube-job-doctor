package report

import "strings"

const (
	maxTextEventMessageRunes = 400
	truncationMarker         = "… [truncated in text; full sanitized message is available in JSON]"
)

func truncateEventMessage(message string) string {
	var output strings.Builder
	count := 0
	truncated := false
	for _, character := range message {
		if count == maxTextEventMessageRunes {
			truncated = true
			break
		}
		output.WriteRune(character)
		count++
	}
	if truncated {
		output.WriteString(truncationMarker)
	}
	return output.String()
}
