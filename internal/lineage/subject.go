// Package lineage parses supported subjects and proves relationships between
// Kubernetes Jobs, Kueue Workloads, and Pods.
package lineage

import (
	"fmt"
	"strings"

	"k8s.io/apimachinery/pkg/util/validation"
)

// Subject is a normalized supported CLI subject.
type Subject struct {
	APIVersion string
	Kind       string
	Resource   string
	Name       string
}

// ParseSubject parses exactly the QueueFlight v0.1 subject aliases.
func ParseSubject(value string) (Subject, error) {
	resource, name, ok := strings.Cut(value, "/")
	if !ok || resource == "" || name == "" || strings.Contains(name, "/") {
		return Subject{}, fmt.Errorf("subject must be RESOURCE/NAME")
	}
	if problems := validation.IsDNS1123Subdomain(name); len(problems) != 0 {
		return Subject{}, fmt.Errorf("invalid subject name %q: %s", name, strings.Join(problems, "; "))
	}

	switch resource {
	case "job", "jobs", "jobs.batch":
		return Subject{APIVersion: "batch/v1", Kind: "Job", Resource: "job", Name: name}, nil
	case "workload", "workloads", "workloads.kueue.x-k8s.io":
		return Subject{
			APIVersion: "kueue.x-k8s.io/v1beta2",
			Kind:       "Workload",
			Resource:   "workload",
			Name:       name,
		}, nil
	default:
		return Subject{}, fmt.Errorf("unsupported subject resource %q", resource)
	}
}

// String returns the canonical QueueFlight subject form.
func (s Subject) String() string {
	return s.Resource + "/" + s.Name
}
