package kubeconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

func TestAddFlagsExposesOnlyApprovedClientFlags(t *testing.T) {
	flags := NewFlags()
	set := pflag.NewFlagSet("test", pflag.ContinueOnError)
	flags.AddFlags(set)
	for _, name := range []string{"kubeconfig", "context", "namespace", "request-timeout"} {
		if set.Lookup(name) == nil {
			t.Fatalf("missing flag %q", name)
		}
	}
	for _, name := range []string{"server", "token", "as", "username", "password"} {
		if set.Lookup(name) != nil {
			t.Fatalf("unsafe/unrequested flag %q was exposed", name)
		}
	}
}

func TestLoadResolvesNamespaceAndSanitizesContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config")
	data := []byte(strings.TrimSpace(`
apiVersion: v1
kind: Config
clusters:
- name: cluster
  cluster:
    server: https://example.invalid
contexts:
- name: private-context-name
  context:
    cluster: cluster
    user: user
    namespace: research
current-context: private-context-name
users:
- name: user
  user: {}
`) + "\n")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}

	flags := NewFlags()
	flags.Kubeconfig = path
	got, err := flags.Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}
	if got.Namespace != "research" {
		t.Fatalf("namespace = %q", got.Namespace)
	}
	if got.RESTConfig.Timeout.String() != defaultRequestTimeout {
		t.Fatalf("timeout = %s", got.RESTConfig.Timeout)
	}
	if got.ContextMarker == "" || strings.Contains(got.ContextMarker, "private-context-name") {
		t.Fatalf("unsafe context marker %q", got.ContextMarker)
	}
}

func TestContextMarkerDeterministic(t *testing.T) {
	first := contextMarker("a")
	second := contextMarker(string([]byte{'a'}))
	if first != second {
		t.Fatal("context marker is not deterministic")
	}
	if contextMarker("a") == contextMarker("b") {
		t.Fatal("context markers unexpectedly match")
	}
	if contextMarker("") != "" {
		t.Fatal("empty context should have empty marker")
	}
}
