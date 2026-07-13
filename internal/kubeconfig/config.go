// Package kubeconfig loads Kubernetes client configuration using cli-runtime
// conventions without exposing kubeconfig content to snapshots.
package kubeconfig

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/spf13/pflag"
	"k8s.io/cli-runtime/pkg/genericclioptions"
	"k8s.io/client-go/rest"
)

const defaultRequestTimeout = "30s"

// Flags contains the only live-client configuration flags QueueFlight exposes.
type Flags struct {
	Kubeconfig     string
	Context        string
	Namespace      string
	RequestTimeout string
}

// Config is the loaded live configuration. ContextMarker is safe to serialize;
// RESTConfig is not.
type Config struct {
	RESTConfig    *rest.Config
	Namespace     string
	ContextMarker string
}

// NewFlags returns default live-client flags.
func NewFlags() *Flags {
	return &Flags{RequestTimeout: defaultRequestTimeout}
}

// AddFlags binds only the approved kubeconfig, context, namespace, and timeout
// flags. In particular it does not expose token, server, or impersonation flags.
func (f *Flags) AddFlags(flags *pflag.FlagSet) {
	f.configFlags().AddFlags(flags)
}

// Load resolves kubeconfig conventions without making a network request.
func (f *Flags) Load() (Config, error) {
	configFlags := f.configFlags()
	restConfig, err := configFlags.ToRESTConfig()
	if err != nil {
		return Config{}, fmt.Errorf("load Kubernetes client configuration: %w", err)
	}
	namespace, _, err := configFlags.ToRawKubeConfigLoader().Namespace()
	if err != nil {
		return Config{}, fmt.Errorf("resolve Kubernetes namespace: %w", err)
	}
	raw, err := configFlags.ToRawKubeConfigLoader().RawConfig()
	if err != nil {
		return Config{}, fmt.Errorf("read Kubernetes context metadata: %w", err)
	}
	contextName := raw.CurrentContext
	if f.Context != "" {
		contextName = f.Context
	}
	return Config{
		RESTConfig:    rest.CopyConfig(restConfig),
		Namespace:     namespace,
		ContextMarker: contextMarker(contextName),
	}, nil
}

func (f *Flags) configFlags() *genericclioptions.ConfigFlags {
	return &genericclioptions.ConfigFlags{
		KubeConfig: &f.Kubeconfig,
		Context:    &f.Context,
		Namespace:  &f.Namespace,
		Timeout:    &f.RequestTimeout,
	}
}

func contextMarker(name string) string {
	if name == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(name))
	return "context:sha256:" + hex.EncodeToString(sum[:8])
}
