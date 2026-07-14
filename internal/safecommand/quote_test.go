package safecommand

import (
	"strings"
	"testing"

	v1alpha1 "github.com/Rionlyu/kube-job-doctor/api/v1alpha1"
)

func TestQuote(t *testing.T) {
	tests := map[string]string{
		"train-42":          "train-42",
		"":                  "''",
		"space name":        "'space name'",
		"$(touch /tmp/pwn)": "'$(touch /tmp/pwn)'",
		"single'quote":      "'single'\"'\"'quote'",
	}
	for input, want := range tests {
		if got := Quote(input); got != want {
			t.Fatalf("Quote(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestSuggestionsAreReadOnlyAndQuoted(t *testing.T) {
	reference := v1alpha1.ObjectReference{Kind: "Job", Namespace: "name space", Name: "job;delete"}
	command := GetYAML(reference)
	if !strings.Contains(command, "'job;delete'") || !strings.Contains(command, "'name space'") {
		t.Fatalf("unsafe command %q", command)
	}
	for _, forbidden := range []string{" patch ", " delete ", " exec ", " logs "} {
		if strings.Contains(" "+command+" ", forbidden) {
			t.Fatalf("command contains %q: %s", forbidden, command)
		}
	}
}

func TestSuggestionsRejectResourceAndOptionInjection(t *testing.T) {
	if got := GetYAML(v1alpha1.ObjectReference{Kind: "--raw=/api/v1/secrets", Name: "anything"}); got != "" {
		t.Fatalf("unsupported kind produced command %q", got)
	}
	command := GetYAML(v1alpha1.ObjectReference{
		Kind: "Job", Namespace: "research", Name: "--raw=/api/v1/secrets",
	})
	separator := strings.Index(command, " -- ")
	injected := strings.Index(command, "--raw=/api/v1/secrets")
	if separator < 0 || injected < separator {
		t.Fatalf("option-like name is not protected by --: %q", command)
	}
	podCommand := DescribePod(v1alpha1.ObjectReference{
		Kind: "Pod", Namespace: "research", Name: "--as=cluster-admin",
	})
	if separator = strings.Index(podCommand, " -- "); separator < 0 ||
		strings.Index(podCommand, "--as=cluster-admin") < separator {
		t.Fatalf("option-like Pod name is not protected by --: %q", podCommand)
	}
}

func FuzzQuote(f *testing.F) {
	f.Add("train-42")
	f.Add("$(touch /tmp/no)")
	f.Add("a'b\nc")
	f.Fuzz(func(t *testing.T, value string) {
		quoted := Quote(value)
		if quoted == "" {
			t.Fatal("Quote returned empty output")
		}
		if !isSafeBare(value) && (!strings.HasPrefix(quoted, "'") || !strings.HasSuffix(quoted, "'")) {
			t.Fatalf("unsafe quoted value %q", quoted)
		}
	})
}
