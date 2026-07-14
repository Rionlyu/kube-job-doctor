// Package messageparse conservatively classifies version-sensitive Kubernetes
// scheduler Event messages. Callers must retain the original Event evidence.
package messageparse

import (
	"strings"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

// Result is one conservative scheduler-message classification.
type Result struct {
	Matched    bool
	Reason     v1alpha1.ReasonCode
	Attributes []v1alpha1.NamedValue
}

// Parse classifies a small allowlist of well-known scheduler fragments. The
// Kubernetes version is accepted so future parsers can gate version-specific
// syntax; v0.1 marks every successful classification as message-derived.
func Parse(message, kubernetesVersion string) Result {
	_ = kubernetesVersion
	lower := strings.ToLower(message)

	if index := indexASCIIFold(message, "insufficient "); index >= 0 {
		start := index + len("insufficient ")
		resource := scanResourceName(message[start:])
		if resource != "" {
			return Result{
				Matched: true,
				Reason:  v1alpha1.ReasonInsufficientResources,
				Attributes: []v1alpha1.NamedValue{{
					Name: "resource", Value: resource,
				}},
			}
		}
	}
	if strings.Contains(lower, "untolerated taint") {
		return Result{Matched: true, Reason: v1alpha1.ReasonUntoleratedTaint, Attributes: []v1alpha1.NamedValue{}}
	}
	if strings.Contains(lower, "didn't match pod's node affinity/selector") ||
		strings.Contains(lower, "didn't match pod affinity/selector") ||
		strings.Contains(lower, "didn't match pod's node selector") {
		return Result{Matched: true, Reason: v1alpha1.ReasonNodeAffinityMismatch, Attributes: []v1alpha1.NamedValue{}}
	}
	if strings.Contains(lower, "didn't match pod topology spread constraints") {
		return Result{Matched: true, Reason: v1alpha1.ReasonTopologySpreadUnsatisfied, Attributes: []v1alpha1.NamedValue{}}
	}
	if strings.Contains(lower, "unbound immediate persistentvolumeclaim") ||
		strings.Contains(lower, "did not find available persistent volumes to bind") ||
		strings.Contains(lower, "volume binding") {
		return Result{Matched: true, Reason: v1alpha1.ReasonVolumeBindingFailed, Attributes: []v1alpha1.NamedValue{}}
	}
	return Result{Matched: false, Reason: v1alpha1.ReasonUnknown, Attributes: []v1alpha1.NamedValue{}}
}

// indexASCIIFold returns a byte offset into value while matching ASCII letters
// case-insensitively. Unlike indexing strings.ToLower(value), the returned
// offset is always safe to use with the original string even when preceding
// Unicode case folding changes the UTF-8 byte length.
func indexASCIIFold(value, pattern string) int {
	if pattern == "" {
		return 0
	}
	for start := 0; start+len(pattern) <= len(value); start++ {
		matched := true
		for offset := range len(pattern) {
			if foldASCII(value[start+offset]) != foldASCII(pattern[offset]) {
				matched = false
				break
			}
		}
		if matched {
			return start
		}
	}
	return -1
}

func foldASCII(value byte) byte {
	if value >= 'A' && value <= 'Z' {
		return value + ('a' - 'A')
	}
	return value
}

func scanResourceName(value string) string {
	end := 0
	for end < len(value) {
		char := value[end]
		if (char >= 'a' && char <= 'z') ||
			(char >= 'A' && char <= 'Z') ||
			(char >= '0' && char <= '9') ||
			char == '.' || char == '/' || char == '-' || char == '_' {
			end++
			continue
		}
		break
	}
	return strings.TrimRight(value[:end], "./-_")
}
