// Package safecommand builds allowlisted read-only kubectl suggestions.
package safecommand

import (
	"strings"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// Quote returns one POSIX-shell-safe argument.
func Quote(value string) string {
	if value != "" && isSafeBare(value) {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", "'\"'\"'") + "'"
}

// Join quotes and joins a fixed command argument vector.
func Join(arguments ...string) string {
	quoted := make([]string, len(arguments))
	for i, argument := range arguments {
		quoted[i] = Quote(argument)
	}
	return strings.Join(quoted, " ")
}

// GetYAML returns a read-only kubectl get command for a normalized reference.
func GetYAML(reference v1alpha1.ObjectReference) string {
	resource, ok := resourceForKind(reference.Kind)
	if !ok || reference.Name == "" {
		return ""
	}
	arguments := []string{"kubectl", "get", resource}
	if reference.Namespace != "" {
		arguments = append(arguments, "-n", reference.Namespace)
	}
	arguments = append(arguments, "-o", "yaml", "--", reference.Name)
	return Join(arguments...)
}

// DescribePod returns a read-only kubectl describe command.
func DescribePod(reference v1alpha1.ObjectReference) string {
	if reference.Name == "" {
		return ""
	}
	arguments := []string{"kubectl", "describe", "pod"}
	if reference.Namespace != "" {
		arguments = append(arguments, "-n", reference.Namespace)
	}
	arguments = append(arguments, "--", reference.Name)
	return Join(arguments...)
}

// EventsForUID returns a UID-scoped read-only Event query.
func EventsForUID(namespace, uid string) string {
	return Join(
		"kubectl", "get", "events", "-n", namespace,
		"--field-selector", "involvedObject.uid="+uid,
	)
}

// AuthCanIGet returns a non-mutating RBAC check.
func AuthCanIGet(resource, namespace string) string {
	arguments := []string{"kubectl", "auth", "can-i"}
	if namespace != "" {
		arguments = append(arguments, "-n", namespace)
	}
	arguments = append(arguments, "--", "get", resource)
	return Join(arguments...)
}

func resourceForKind(kind string) (string, bool) {
	switch strings.ToLower(kind) {
	case "job":
		return "jobs.batch", true
	case "workload":
		return "workloads.kueue.x-k8s.io", true
	case "localqueue":
		return "localqueues.kueue.x-k8s.io", true
	case "clusterqueue":
		return "clusterqueues.kueue.x-k8s.io", true
	case "resourceflavor":
		return "resourceflavors.kueue.x-k8s.io", true
	case "admissioncheck":
		return "admissionchecks.kueue.x-k8s.io", true
	case "pod":
		return "pods", true
	case "event":
		return "events", true
	default:
		return "", false
	}
}

func isSafeBare(value string) bool {
	for _, char := range value {
		switch {
		case char >= 'a' && char <= 'z':
		case char >= 'A' && char <= 'Z':
		case char >= '0' && char <= '9':
		case strings.ContainsRune("_@%+=:,./-", char):
		default:
			return false
		}
	}
	return true
}
